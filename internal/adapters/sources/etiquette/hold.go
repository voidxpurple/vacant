package etiquette

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var ErrHostHeld = errors.New("host held until the time it stated")

func RetryAfter(value string, now time.Time) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return now.Add(time.Duration(seconds) * time.Second), true
	}
	if date, err := http.ParseTime(value); err == nil {
		return date, true
	}
	return time.Time{}, false
}

func (c *Client) Hold(host string, until time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if until.After(c.holds[host]) {
		c.holds[host] = until
	}
}

func (c *Client) heldUntil(host string) (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	until := c.holds[host]
	return until, c.clock.Now().Before(until)
}

func (c *Client) holdIfAsked(host string, resp *http.Response) {
	if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusServiceUnavailable {
		return
	}
	if until, ok := RetryAfter(resp.Header.Get("Retry-After"), c.clock.Now()); ok {
		c.Hold(host, until)
	}
}
