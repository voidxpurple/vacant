package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

const (
	b2ListFileNamesPath = "/b2api/v4/b2_list_file_names"
	b2DownloadPath      = "/file/"
	b2UploadedAction    = "upload"
)

type b2ListResponse struct {
	Files []struct {
		FileName string `json:"fileName"`
		Action   string `json:"action"`
	} `json:"files"`
	NextFileName string `json:"nextFileName"`
}

func (u *B2Uploader) listFileNames(ctx context.Context, auth b2Auth, prefix string) ([]string, error) {
	var names []string
	query := url.Values{"bucketId": {auth.bucketID}, "prefix": {prefix}}
	for {
		page, err := u.listPage(ctx, auth, query)
		if err != nil {
			return nil, err
		}
		for _, file := range page.Files {
			if file.Action == b2UploadedAction {
				names = append(names, file.FileName)
			}
		}
		if page.NextFileName == "" {
			return names, nil
		}
		query.Set("startFileName", page.NextFileName)
	}
}

func (u *B2Uploader) listPage(ctx context.Context, auth b2Auth, query url.Values) (b2ListResponse, error) {
	reqCtx, cancel := context.WithTimeout(ctx, u.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, auth.apiURL+b2ListFileNamesPath+"?"+query.Encode(), nil)
	if err != nil {
		return b2ListResponse{}, fmt.Errorf("b2 list file names: build request: %w", sanitizeTransportErr(err))
	}
	req.Header.Set("Authorization", auth.token)

	body, err := u.roundTripJSON(req, "b2 list file names")
	if err != nil {
		return b2ListResponse{}, err
	}
	var parsed b2ListResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return b2ListResponse{}, fmt.Errorf("b2 list file names: decode response: %w", err)
	}
	return parsed, nil
}

func (u *B2Uploader) download(ctx context.Context, auth b2Auth, name string, dst io.Writer) (retErr error) {
	if auth.downloadURL == "" {
		return errors.New("b2 download: no download url in the authorization")
	}
	reqCtx, cancel := context.WithTimeout(ctx, u.timeout)
	defer cancel()

	target := auth.downloadURL + b2DownloadPath + url.PathEscape(u.bucket) + "/" + url.PathEscape(name)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
	if err != nil {
		return fmt.Errorf("b2 download: build request: %w", sanitizeTransportErr(err))
	}
	req.Header.Set("Authorization", auth.token)

	resp, err := u.transport.RoundTrip(req)
	if err != nil {
		return fmt.Errorf("b2 download: request failed: %w", sanitizeTransportErr(err))
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil && retErr == nil {
			retErr = fmt.Errorf("b2 download: close response: %w", closeErr)
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("b2 download: status %d", resp.StatusCode)
	}
	written, err := io.Copy(dst, resp.Body)
	if err != nil {
		return fmt.Errorf("b2 download: copy: %w", err)
	}
	if resp.ContentLength >= 0 && written != resp.ContentLength {
		return fmt.Errorf("b2 download: got %d of %d bytes", written, resp.ContentLength)
	}
	return nil
}
