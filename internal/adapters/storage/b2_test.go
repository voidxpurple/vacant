package storage_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
)

func writeSnapshotFixture(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vacant-20261223T000000Z.db")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

func TestB2UploadSucceedsUsingAuthorizeBucketIDAndRootFileName(t *testing.T) {
	const (
		keyID      = "005testkeyid"
		appKey     = "K005testappkey"
		bucketName = "vacant-test-bucket"
		bucketID   = "bucket-id-99"
		acctHeader = "acct-hdr-999"
		upHeader   = "up-hdr-888"
	)
	payload := []byte("SQLite format 3\x00backup-bytes")
	snapshot := writeSnapshotFixture(t, payload)

	var paths []string
	var gotFileName, gotSha1, gotContentType, gotUpAuth string
	var gotBody []byte
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/b2api/v4/b2_authorize_account":
			wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(keyID+":"+appKey))
			if r.Header.Get("Authorization") != wantAuth {
				t.Errorf("authorize auth header = %q, want %q", r.Header.Get("Authorization"), wantAuth)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(map[string]any{
				"authorizationToken": acctHeader,
				"apiInfo": map[string]any{
					"storageApi": map[string]any{
						"apiUrl": srv.URL,
						"allowed": map[string]any{
							"buckets": []map[string]string{
								{"id": bucketID, "name": bucketName},
							},
						},
					},
				},
			}); err != nil {
				t.Errorf("encode authorize: %v", err)
			}
		case "/b2api/v4/b2_get_upload_url":
			if r.Header.Get("Authorization") != acctHeader {
				t.Errorf("get_upload_url auth = %q", r.Header.Get("Authorization"))
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			var reqBody struct {
				BucketID string `json:"bucketId"`
			}
			if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil || reqBody.BucketID != bucketID {
				t.Errorf("get_upload_url body = %+v, err = %v", reqBody, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(map[string]string{
				"uploadUrl":          srv.URL + "/b2api/v4/b2_upload_file/pod-1",
				"authorizationToken": upHeader,
			}); err != nil {
				t.Errorf("encode upload url: %v", err)
			}
		case "/b2api/v4/b2_upload_file/pod-1":
			gotUpAuth = r.Header.Get("Authorization")
			gotFileName = r.Header.Get("X-Bz-File-Name")
			gotSha1 = r.Header.Get("X-Bz-Content-Sha1")
			gotContentType = r.Header.Get("Content-Type")
			var err error
			gotBody, err = io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read upload body: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(map[string]string{"fileId": "file-1"}); err != nil {
				t.Errorf("encode upload response: %v", err)
			}
		default:
			t.Errorf("unexpected B2 endpoint called: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	uploader := storage.NewB2Uploader(storage.B2Config{
		KeyID:          keyID,
		ApplicationKey: appKey,
		Bucket:         bucketName,
		AuthURL:        srv.URL + "/b2api/v4/b2_authorize_account",
		Transport:      srv.Client().Transport,
	})
	if err := uploader.Upload(context.Background(), snapshot); err != nil {
		t.Fatalf("Upload: %v", err)
	}
	wantPaths := []string{
		"/b2api/v4/b2_authorize_account",
		"/b2api/v4/b2_get_upload_url",
		"/b2api/v4/b2_upload_file/pod-1",
	}
	if strings.Join(paths, ",") != strings.Join(wantPaths, ",") {
		t.Errorf("paths = %v, want %v", paths, wantPaths)
	}
	if gotUpAuth != upHeader {
		t.Errorf("upload auth = %q, want %q", gotUpAuth, upHeader)
	}
	if gotFileName != "vacant-20261223T000000Z.db" {
		t.Errorf("X-Bz-File-Name = %q, want vacant-20261223T000000Z.db", gotFileName)
	}
	if gotSha1 != "do_not_verify" {
		t.Errorf("X-Bz-Content-Sha1 = %q, want do_not_verify", gotSha1)
	}
	if gotContentType != "application/octet-stream" {
		t.Errorf("Content-Type = %q, want application/octet-stream", gotContentType)
	}
	if string(gotBody) != string(payload) {
		t.Errorf("uploaded body = %q, want %q", gotBody, payload)
	}
}

func writeTestJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("encode json: %v", err)
	}
}

func writeTestText(t *testing.T, w http.ResponseWriter, s string) {
	t.Helper()
	n, err := io.WriteString(w, s)
	if err != nil || n != len(s) {
		t.Errorf("write body (%d/%d): %v", n, len(s), err)
	}
}

func TestB2UploadFailsWithoutLeakingCredentialsOrTokens(t *testing.T) {
	const (
		keyID      = "canary-id-999"
		appKey     = "canary-app-888"
		acctHeader = "canary-acct-777"
		upHeader   = "canary-up-666"
		bucket     = "vacant-bucket"
	)
	snapshot := writeSnapshotFixture(t, []byte("db"))

	cases := map[string]http.HandlerFunc{
		"authorize 401": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			writeTestText(t, w, `{"code":"unauthorized","message":"bad `+keyID+` `+appKey+`"}`)
		},
		"missing bucket id": func(w http.ResponseWriter, _ *http.Request) {
			writeTestJSON(t, w, map[string]any{
				"authorizationToken": acctHeader,
				"apiInfo": map[string]any{
					"storageApi": map[string]any{
						"apiUrl": "http://127.0.0.1:1",
						"allowed": map[string]any{
							"buckets": []map[string]string{{"id": "other-id", "name": "other-bucket"}},
						},
					},
				},
			})
		},
		"upload 500": func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/b2api/v4/b2_authorize_account":
				writeTestJSON(t, w, map[string]any{
					"authorizationToken": acctHeader,
					"apiInfo": map[string]any{
						"storageApi": map[string]any{
							"apiUrl":  "http://" + r.Host,
							"allowed": map[string]any{"buckets": []map[string]string{{"id": "b1", "name": bucket}}},
						},
					},
				})
			case "/b2api/v4/b2_get_upload_url":
				writeTestJSON(t, w, map[string]string{
					"uploadUrl":          "http://" + r.Host + "/upload",
					"authorizationToken": upHeader,
				})
			case "/upload":
				w.WriteHeader(http.StatusInternalServerError)
				writeTestText(t, w, `{"code":"internal_error","message":"`+upHeader+`"}`)
			}
		},
	}

	for name, handler := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(handler)
			defer srv.Close()

			uploader := storage.NewB2Uploader(storage.B2Config{
				KeyID:          keyID,
				ApplicationKey: appKey,
				Bucket:         bucket,
				AuthURL:        srv.URL + "/b2api/v4/b2_authorize_account",
				Transport:      srv.Client().Transport,
				Timeout:        2 * time.Second,
			})
			err := uploader.Upload(context.Background(), snapshot)
			if err == nil {
				t.Fatal("Upload = nil, want error")
			}
			msg := err.Error()
			for _, secret := range []string{keyID, appKey, acctHeader, upHeader} {
				if strings.Contains(msg, secret) {
					t.Errorf("error %q leaks %q", msg, secret)
				}
			}
		})
	}
}

func TestB2UploadCoversAdditionalPaths(t *testing.T) {
	t.Run("legacy v3 bucket fields and empty snapshot", func(t *testing.T) {
		snapshot := writeSnapshotFixture(t, nil)
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/b2api/v4/b2_authorize_account":
				writeTestJSON(t, w, map[string]any{
					"authorizationToken": "acct-tok",
					"apiInfo": map[string]any{
						"storageApi": map[string]any{
							"apiUrl":     srv.URL,
							"bucketId":   "legacy-id",
							"bucketName": "vacant-bucket",
						},
					},
				})
			case "/b2api/v4/b2_get_upload_url":
				writeTestJSON(t, w, map[string]string{
					"uploadUrl":          srv.URL + "/upload",
					"authorizationToken": "up-tok",
				})
			case "/upload":
				writeTestJSON(t, w, map[string]string{"fileId": "f1"})
			}
		}))
		defer srv.Close()

		uploader := storage.NewB2Uploader(storage.B2Config{
			KeyID:          "k",
			ApplicationKey: "a",
			Bucket:         "vacant-bucket",
			AuthURL:        srv.URL + "/b2api/v4/b2_authorize_account",
			Transport:      srv.Client().Transport,
		})
		if err := uploader.Upload(context.Background(), snapshot); err != nil {
			t.Fatalf("Upload: %v", err)
		}
	})

	t.Run("get_upload_url error and missing file", func(t *testing.T) {
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/b2api/v4/b2_authorize_account":
				writeTestJSON(t, w, map[string]any{
					"authorizationToken": "acct-tok",
					"apiInfo": map[string]any{
						"storageApi": map[string]any{
							"apiUrl":  srv.URL,
							"allowed": map[string]any{"buckets": []map[string]string{{"id": "b1", "name": "vacant-bucket"}}},
						},
					},
				})
			case "/b2api/v4/b2_get_upload_url":
				w.WriteHeader(http.StatusServiceUnavailable)
				writeTestText(t, w, "unavailable")
			}
		}))
		defer srv.Close()

		uploader := storage.NewB2Uploader(storage.B2Config{
			KeyID:          "k",
			ApplicationKey: "a",
			Bucket:         "vacant-bucket",
			AuthURL:        srv.URL + "/b2api/v4/b2_authorize_account",
			Transport:      srv.Client().Transport,
		})
		snapshot := writeSnapshotFixture(t, []byte("x"))
		if err := uploader.Upload(context.Background(), snapshot); err == nil {
			t.Fatal("Upload = nil, want error on 503")
		}
	})

	t.Run("missing snapshot file and transport error", func(t *testing.T) {
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/b2api/v4/b2_authorize_account":
				writeTestJSON(t, w, map[string]any{
					"authorizationToken": "acct-tok",
					"apiInfo": map[string]any{
						"storageApi": map[string]any{
							"apiUrl":  srv.URL,
							"allowed": map[string]any{"buckets": []map[string]string{{"id": "b1", "name": "vacant-bucket"}}},
						},
					},
				})
			case "/b2api/v4/b2_get_upload_url":
				writeTestJSON(t, w, map[string]string{
					"uploadUrl":          srv.URL + "/upload",
					"authorizationToken": "up-tok",
				})
			}
		}))
		defer srv.Close()

		uploader := storage.NewB2Uploader(storage.B2Config{
			KeyID:          "k",
			ApplicationKey: "a",
			Bucket:         "vacant-bucket",
			AuthURL:        srv.URL + "/b2api/v4/b2_authorize_account",
			Transport:      srv.Client().Transport,
		})
		if err := uploader.Upload(context.Background(), filepath.Join(t.TempDir(), "missing.db")); err == nil {
			t.Fatal("Upload = nil, want error for missing snapshot")
		}

		badUploader := storage.NewB2Uploader(storage.B2Config{
			KeyID:          "k",
			ApplicationKey: "a",
			Bucket:         "vacant-bucket",
			AuthURL:        "http://127.0.0.1:1/bad",
		})
		snapshot := writeSnapshotFixture(t, []byte("x"))
		if err := badUploader.Upload(context.Background(), snapshot); err == nil {
			t.Fatal("Upload = nil, want transport error")
		}
	})
}
