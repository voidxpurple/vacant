package etiquette

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"vacant/internal/app"
)

const (
	defaultTimeout         = 15 * time.Second
	defaultMaxBodyBytes    = 2 << 20
	defaultMaxRedirects    = 5
	defaultRequestInterval = 5 * time.Second
)

var (
	ErrBodyTooLarge     = errors.New("response body over the size limit")
	ErrTooManyRedirects = errors.New("too many redirects")
)

type ClientConfig struct {
	Version         string
	Timeout         time.Duration
	MaxBodyBytes    int64
	MaxRedirects    int
	RequestInterval time.Duration
}

func DefaultClientConfig(version string) ClientConfig {
	return ClientConfig{
		Version:         version,
		Timeout:         defaultTimeout,
		MaxBodyBytes:    defaultMaxBodyBytes,
		MaxRedirects:    defaultMaxRedirects,
		RequestInterval: defaultRequestInterval,
	}
}

type Response struct {
	StatusCode  int
	Header      http.Header
	Body        []byte
	NotModified bool
	Host        string
}

type validators struct {
	etag         string
	lastModified string
}

type Client struct {
	http         *http.Client
	robots       *RobotsChecker
	limiter      *HostLimiter
	userAgent    string
	timeout      time.Duration
	maxBodyBytes int64
	maxRedirects int
	clock        app.Clock

	mu         sync.Mutex
	validators map[string]validators
	holds      map[string]time.Time
}

func NewClient(cfg ClientConfig, clock app.Clock, sleep Sleep) *Client {
	userAgent := UserAgent(cfg.Version)
	limiter := NewHostLimiter(clock, cfg.RequestInterval, sleep)
	shared := &http.Client{Timeout: cfg.Timeout, CheckRedirect: keepRedirectResponse}
	return &Client{
		http:         shared,
		robots:       NewRobotsChecker(shared, clock, limiter, userAgent),
		limiter:      limiter,
		userAgent:    userAgent,
		timeout:      cfg.Timeout,
		maxBodyBytes: cfg.MaxBodyBytes,
		maxRedirects: cfg.MaxRedirects,
		validators:   map[string]validators{},
		clock:        clock,
		holds:        map[string]time.Time{},
	}
}

func keepRedirectResponse(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

func (c *Client) Get(ctx context.Context, target string) (Response, error) {
	return c.get(ctx, target, true)
}

func (c *Client) GetWithoutValidators(ctx context.Context, target string) (Response, error) {
	return c.get(ctx, target, false)
}

func (c *Client) get(ctx context.Context, target string, useValidators bool) (Response, error) {
	next, err := url.Parse(target)
	if err != nil {
		return Response{}, fmt.Errorf("parse %s: %w", target, err)
	}
	header := http.Header{}
	header.Set("User-Agent", c.userAgent)
	if useValidators {
		setValidators(header, c.known(target))
	}
	for hops := 0; ; hops++ {
		if err := c.admit(ctx, next); err != nil {
			return Response{}, fmt.Errorf("get %s: %w", target, err)
		}
		answer, location, err := c.exchange(ctx, target, next, header)
		if err != nil {
			return Response{}, fmt.Errorf("get %s: %w", target, err)
		}
		if location == nil {
			return answer, nil
		}
		if hops == c.maxRedirects {
			return Response{}, fmt.Errorf("get %s: %w: stopped after %d", target, ErrTooManyRedirects, hops)
		}
		next = location
		header = http.Header{}
		header.Set("User-Agent", c.userAgent)
	}
}

func redirectTarget(resp *http.Response) (*url.URL, bool) {
	switch resp.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	default:
		return nil, false
	}
	location, err := resp.Location()
	if err != nil {
		return nil, false
	}
	return location, true
}

func (c *Client) exchange(ctx context.Context, key string, target *url.URL, header http.Header) (Response, *url.URL, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return Response{}, nil, fmt.Errorf("build request for %s: %w", target, err)
	}
	req.Header = header
	resp, err := c.http.Do(req)
	if err != nil {
		return Response{}, nil, fmt.Errorf("send %s: %w", target, err)
	}
	location, redirected := redirectTarget(resp)
	if !redirected {
		answer, err := c.read(key, resp)
		return answer, nil, err
	}
	if err := resp.Body.Close(); err != nil {
		return Response{}, nil, fmt.Errorf("close redirect body of %s: %w", target, err)
	}
	return Response{}, location, nil
}

func (c *Client) read(target string, resp *http.Response) (Response, error) {
	body, readErr := c.readBody(resp.Body)
	if closeErr := resp.Body.Close(); readErr == nil && closeErr != nil {
		readErr = fmt.Errorf("close body: %w", closeErr)
	}
	if readErr != nil {
		return Response{}, fmt.Errorf("read %s: %w", target, readErr)
	}
	if resp.StatusCode == http.StatusOK {
		c.remember(target, resp.Header)
	}
	host := resp.Request.URL.Host
	c.holdIfAsked(host, resp)
	return Response{
		StatusCode:  resp.StatusCode,
		Header:      resp.Header,
		Body:        body,
		NotModified: resp.StatusCode == http.StatusNotModified,
		Host:        host,
	}, nil
}

func (c *Client) admit(ctx context.Context, target *url.URL) error {
	if until, held := c.heldUntil(target.Host); held {
		return fmt.Errorf("admit %s: %w: %s", target, ErrHostHeld, until.Format(time.RFC3339))
	}
	if err := c.robots.Check(ctx, target); err != nil {
		return fmt.Errorf("admit %s: %w", target, err)
	}
	if err := c.limiter.Wait(ctx, target.Host); err != nil {
		return fmt.Errorf("admit %s: %w", target, err)
	}
	return nil
}

func (c *Client) readBody(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, c.maxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if int64(len(data)) > c.maxBodyBytes {
		return nil, fmt.Errorf("%w of %d bytes", ErrBodyTooLarge, c.maxBodyBytes)
	}
	if len(data) == 0 {
		return nil, nil
	}
	return data, nil
}

func setValidators(header http.Header, known validators) {
	if known.etag != "" {
		header.Set("If-None-Match", known.etag)
	}
	if known.lastModified != "" {
		header.Set("If-Modified-Since", known.lastModified)
	}
}

func (c *Client) known(target string) validators {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.validators[target]
}

func (c *Client) remember(target string, header http.Header) {
	known := validators{etag: header.Get("ETag"), lastModified: header.Get("Last-Modified")}
	c.mu.Lock()
	defer c.mu.Unlock()
	if known == (validators{}) {
		delete(c.validators, target)
		return
	}
	c.validators[target] = known
}
