package storage

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

const (
	defaultB2AuthURL    = "https://api.backblazeb2.com/b2api/v4/b2_authorize_account"
	defaultB2Timeout    = 30 * time.Second
	maxB2ResponseBytes  = 1 << 20
	b2GetUploadURLPath  = "/b2api/v4/b2_get_upload_url"
	b2DoNotVerifySHA1   = "do_not_verify"
	b2ContentTypeBinary = "application/octet-stream"
)

type B2Config struct {
	KeyID          string
	ApplicationKey string
	Bucket         string
	AuthURL        string
	Transport      http.RoundTripper
	Timeout        time.Duration
}

type B2Uploader struct {
	keyID          string
	applicationKey string
	bucket         string
	authURL        string
	transport      http.RoundTripper
	timeout        time.Duration
}

func NewB2Uploader(cfg B2Config) *B2Uploader {
	authURL := cfg.AuthURL
	if authURL == "" {
		authURL = defaultB2AuthURL
	}
	transport := cfg.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultB2Timeout
	}
	return &B2Uploader{
		keyID:          cfg.KeyID,
		applicationKey: cfg.ApplicationKey,
		bucket:         cfg.Bucket,
		authURL:        authURL,
		transport:      transport,
		timeout:        timeout,
	}
}

func (u *B2Uploader) Upload(ctx context.Context, snapshotPath string) error {
	auth, err := u.authorize(ctx)
	if err != nil {
		return err
	}
	target, err := u.uploadTarget(ctx, auth)
	if err != nil {
		return err
	}
	return u.uploadFile(ctx, target, snapshotPath)
}

type b2Auth struct {
	apiURL      string
	downloadURL string
	token       string
	bucketID    string
}

type b2AuthResponse struct {
	AuthorizationToken string `json:"authorizationToken"`
	APIInfo            struct {
		StorageAPI struct {
			APIURL      string `json:"apiUrl"`
			DownloadURL string `json:"downloadUrl"`
			BucketID    string `json:"bucketId"`
			BucketName  string `json:"bucketName"`
			Allowed     struct {
				Buckets []struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"buckets"`
			} `json:"allowed"`
		} `json:"storageApi"`
	} `json:"apiInfo"`
}

func (u *B2Uploader) authorize(ctx context.Context) (b2Auth, error) {
	reqCtx, cancel := context.WithTimeout(ctx, u.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u.authURL, nil)
	if err != nil {
		return b2Auth{}, fmt.Errorf("b2 authorize: build request: %w", err)
	}
	credentials := base64.StdEncoding.EncodeToString([]byte(u.keyID + ":" + u.applicationKey))
	req.Header.Set("Authorization", "Basic "+credentials)

	body, err := u.roundTripJSON(req, "b2 authorize")
	if err != nil {
		return b2Auth{}, err
	}
	var parsed b2AuthResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return b2Auth{}, fmt.Errorf("b2 authorize: decode response: %w", err)
	}
	storageAPI := parsed.APIInfo.StorageAPI
	if parsed.AuthorizationToken == "" || storageAPI.APIURL == "" {
		return b2Auth{}, errors.New("b2 authorize: incomplete response")
	}
	bucketID := findAuthorizedBucketID(storageAPI.Allowed.Buckets, storageAPI.BucketID, storageAPI.BucketName, u.bucket)
	if bucketID == "" {
		return b2Auth{}, errors.New("b2 authorize: bucket id not present in response")
	}
	return b2Auth{
		apiURL:      storageAPI.APIURL,
		downloadURL: storageAPI.DownloadURL,
		token:       parsed.AuthorizationToken,
		bucketID:    bucketID,
	}, nil
}

func findAuthorizedBucketID(
	buckets []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	},
	legacyID string,
	legacyName string,
	wantBucket string,
) string {
	for _, b := range buckets {
		if b.Name == wantBucket && b.ID != "" {
			return b.ID
		}
	}
	if legacyName == wantBucket && legacyID != "" {
		return legacyID
	}
	return ""
}

type b2UploadTarget struct {
	url   string
	token string
}

type b2GetUploadURLResponse struct {
	UploadURL          string `json:"uploadUrl"`
	AuthorizationToken string `json:"authorizationToken"`
}

func (u *B2Uploader) uploadTarget(ctx context.Context, auth b2Auth) (b2UploadTarget, error) {
	reqCtx, cancel := context.WithTimeout(ctx, u.timeout)
	defer cancel()

	payload, err := json.Marshal(struct {
		BucketID string `json:"bucketId"`
	}{BucketID: auth.bucketID})
	if err != nil {
		return b2UploadTarget{}, fmt.Errorf("b2 get upload url: encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, auth.apiURL+b2GetUploadURLPath, bytes.NewReader(payload))
	if err != nil {
		return b2UploadTarget{}, fmt.Errorf("b2 get upload url: build request: %w", err)
	}
	req.Header.Set("Authorization", auth.token)
	req.Header.Set("Content-Type", "application/json")

	body, err := u.roundTripJSON(req, "b2 get upload url")
	if err != nil {
		return b2UploadTarget{}, err
	}
	var parsed b2GetUploadURLResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return b2UploadTarget{}, fmt.Errorf("b2 get upload url: decode response: %w", err)
	}
	if parsed.UploadURL == "" || parsed.AuthorizationToken == "" {
		return b2UploadTarget{}, errors.New("b2 get upload url: incomplete response")
	}
	return b2UploadTarget{
		url:   parsed.UploadURL,
		token: parsed.AuthorizationToken,
	}, nil
}

func (u *B2Uploader) uploadFile(ctx context.Context, target b2UploadTarget, snapshotPath string) (retErr error) {
	reqCtx, cancel := context.WithTimeout(ctx, u.timeout)
	defer cancel()

	dir, err := os.OpenRoot(filepath.Dir(snapshotPath))
	if err != nil {
		return fmt.Errorf("b2 upload file: open snapshot dir: %w", err)
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil && retErr == nil {
			retErr = fmt.Errorf("b2 upload file: close snapshot dir: %w", closeErr)
		}
	}()

	file, err := dir.Open(filepath.Base(snapshotPath))
	if err != nil {
		return fmt.Errorf("b2 upload file: open snapshot: %w", err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil && !errors.Is(closeErr, os.ErrClosed) && retErr == nil {
			retErr = fmt.Errorf("b2 upload file: close snapshot: %w", closeErr)
		}
	}()

	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("b2 upload file: stat snapshot: %w", err)
	}
	var body io.Reader = file
	if info.Size() == 0 {
		body = http.NoBody
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, target.url, body)
	if err != nil {
		return fmt.Errorf("b2 upload file: build request: %w", err)
	}
	req.ContentLength = info.Size()
	req.Header.Set("Authorization", target.token)
	req.Header.Set("X-Bz-File-Name", url.PathEscape(filepath.Base(snapshotPath)))
	req.Header.Set("Content-Type", b2ContentTypeBinary)
	req.Header.Set("X-Bz-Content-Sha1", b2DoNotVerifySHA1)

	respBody, err := u.roundTripJSON(req, "b2 upload file")
	if err != nil {
		return err
	}
	if len(respBody) == 0 {
		return errors.New("b2 upload file: empty response")
	}
	return nil
}

type b2ErrorResponse struct {
	Code string `json:"code"`
}

func (u *B2Uploader) roundTripJSON(req *http.Request, step string) ([]byte, error) {
	resp, err := u.transport.RoundTrip(req)
	if err != nil {
		return nil, fmt.Errorf("%s: request failed: %w", step, sanitizeTransportErr(err))
	}
	limited := io.LimitReader(resp.Body, maxB2ResponseBytes)
	body, readErr := io.ReadAll(limited)
	closeErr := resp.Body.Close()
	if readErr != nil {
		return nil, fmt.Errorf("%s: read response: %w", step, readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("%s: close response: %w", step, closeErr)
	}
	if resp.StatusCode != http.StatusOK {
		var b2Err b2ErrorResponse
		if err := json.Unmarshal(body, &b2Err); err == nil && b2Err.Code != "" {
			return nil, fmt.Errorf("%s: status %d (%s)", step, resp.StatusCode, b2Err.Code)
		}
		return nil, fmt.Errorf("%s: status %d", step, resp.StatusCode)
	}
	return body, nil
}

func sanitizeTransportErr(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		return fmt.Errorf("%s: %w", urlErr.Op, urlErr.Err)
	}
	return err
}
