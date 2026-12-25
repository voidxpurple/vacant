package storage_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

const (
	restoreKeyID  = "canary-restore-key-id"
	restoreAppKey = "canary-restore-app-key"
	restoreBucket = "canary-restore-bucket"
)

var errUnreachable = errors.New("connection refused")

type fakeBucket struct {
	copies        map[string][]byte
	hidden        []string
	pageSize      int
	cut           string
	short         string
	listStatus    int
	downloadURL   string
	downloadCode  int
	unreachable   bool
	calls         []string
	downloadNames []string
}

func newFakeBucket(copies map[string][]byte) *fakeBucket {
	return &fakeBucket{copies: copies, pageSize: 100, downloadURL: "https://download.example"}
}

func (b *fakeBucket) RoundTrip(req *http.Request) (*http.Response, error) {
	b.calls = append(b.calls, req.URL.Path)
	if b.unreachable {
		return nil, &url.Error{Op: "Get", URL: "https://" + restoreBucket + ".example", Err: errUnreachable}
	}
	switch {
	case req.URL.Path == "/b2api/v4/b2_authorize_account":
		return jsonResponse(http.StatusOK, map[string]any{
			"authorizationToken": "account-token",
			"apiInfo": map[string]any{"storageApi": map[string]any{
				"apiUrl":      "https://api.example",
				"downloadUrl": b.downloadURL,
				"allowed": map[string]any{
					"buckets": []map[string]string{{"id": "bucket-1", "name": restoreBucket}},
				},
			}},
		})
	case req.Header.Get("Authorization") != "account-token":
		return jsonResponse(http.StatusUnauthorized, map[string]string{"code": "bad_auth_token"})
	case req.URL.Path == "/b2api/v4/b2_list_file_names":
		return b.list(req)
	default:
		return b.download(req)
	}
}

func (b *fakeBucket) list(req *http.Request) (*http.Response, error) {
	if b.listStatus != 0 {
		return jsonResponse(b.listStatus, map[string]string{"code": "transaction_cap_exceeded"})
	}
	query := req.URL.Query()
	if query.Get("bucketId") != "bucket-1" || query.Get("prefix") != "vacant-" {
		return jsonResponse(http.StatusBadRequest, map[string]string{"code": "bad_request"})
	}
	var names []string
	for name := range b.copies {
		names = append(names, name)
	}
	names = append(names, b.hidden...)
	slices.Sort(names)
	start, found := slices.BinarySearch(names, query.Get("startFileName"))
	if !found && query.Has("startFileName") {
		return jsonResponse(http.StatusBadRequest, map[string]string{"code": "bad_request"})
	}
	end := min(start+b.pageSize, len(names))
	files := []map[string]string{}
	for _, name := range names[start:end] {
		action := "upload"
		if slices.Contains(b.hidden, name) {
			action = "hide"
		}
		files = append(files, map[string]string{"fileName": name, "action": action})
	}
	var next any
	if end < len(names) {
		next = names[end]
	}
	return jsonResponse(http.StatusOK, map[string]any{"files": files, "nextFileName": next})
}

func (b *fakeBucket) download(req *http.Request) (*http.Response, error) {
	name, found := strings.CutPrefix(req.URL.Path, "/file/"+restoreBucket+"/")
	b.downloadNames = append(b.downloadNames, name)
	content, ok := b.copies[name]
	if !found || !ok || b.downloadCode != 0 {
		return jsonResponse(http.StatusNotFound, map[string]string{"code": "not_found"})
	}
	var body io.Reader = bytes.NewReader(content)
	if name == b.cut {
		body = io.MultiReader(
			bytes.NewReader(content[:len(content)/2]),
			iotest.ErrReader(io.ErrUnexpectedEOF))
	}
	response := &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body), ContentLength: -1}
	if name == b.short {
		response.ContentLength = int64(len(content)) + 1
	}
	return response, nil
}

func jsonResponse(status int, v any) (*http.Response, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("encode response: %w", err)
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(data))}, nil
}

type restoreRig struct {
	path   string
	bucket *fakeBucket
	logs   *bytes.Buffer
}

func newRestoreRig(t *testing.T, bucket *fakeBucket) *restoreRig {
	t.Helper()
	return &restoreRig{
		path:   filepath.Join(t.TempDir(), "vacant.db"),
		bucket: bucket,
		logs:   &bytes.Buffer{},
	}
}

func (r *restoreRig) restore() bool {
	return storage.RestoreAtStart(context.Background(), r.path, storage.B2Config{
		KeyID:          restoreKeyID,
		ApplicationKey: restoreAppKey,
		Bucket:         restoreBucket,
		Transport:      r.bucket,
	}, testkit.NewFakeClock(restoreTime), slog.New(slog.NewJSONHandler(r.logs, nil)))
}

var restoreTime = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

func (r *restoreRig) blockPath() string { return r.path + ".upload-block" }

func (r *restoreRig) assertLevels(t *testing.T, errorLines, warnLines int) {
	t.Helper()
	got := r.logs.String()
	if n := strings.Count(got, `"level":"ERROR"`); n != errorLines {
		t.Errorf("error lines = %d, want %d:\n%s", n, errorLines, got)
	}
	if n := strings.Count(got, `"level":"WARN"`); n != warnLines {
		t.Errorf("warn lines = %d, want %d:\n%s", n, warnLines, got)
	}
	for _, secret := range []string{restoreKeyID, restoreAppKey, restoreBucket, "account-token"} {
		if strings.Contains(got, secret) {
			t.Errorf("logs leak %q:\n%s", secret, got)
		}
	}
}

func (r *restoreRig) assertFolder(t *testing.T, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(r.path))
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	if !slices.Equal(got, want) {
		t.Errorf("folder = %v, want %v", got, want)
	}
}

func (r *restoreRig) assertGuild(t *testing.T, want string) {
	t.Helper()
	record, found, err := storage.NewSetupRecords(openFile(t, r.path)).ReadSetup(context.Background())
	if err != nil || !found || record.GuildID != want {
		t.Errorf("setup = %+v, %v, %v; want guild %q", record, found, err, want)
	}
}

func databaseBytes(t *testing.T, fill func(*sql.DB)) []byte {
	t.Helper()
	dir := t.TempDir()
	db, err := storage.Open(context.Background(), storage.DSN(filepath.Join(dir, "copy.db")))
	if err != nil {
		t.Fatalf("open copy: %v", err)
	}
	fill(db)
	if err := db.Close(); err != nil {
		t.Fatalf("close copy: %v", err)
	}
	return readCopy(t, dir)
}

func readCopy(t *testing.T, dir string) []byte {
	t.Helper()
	content, err := fs.ReadFile(os.DirFS(dir), "copy.db")
	if err != nil {
		t.Fatalf("read copy: %v", err)
	}
	return content
}

func setupCopy(t *testing.T, guild string) []byte {
	t.Helper()
	return databaseBytes(t, func(db *sql.DB) {
		err := storage.NewSetupRecords(db).WriteSetup(context.Background(), app.SetupRecord{
			GuildID: guild, ForumID: "forum", Locale: app.LocaleEnglish,
		})
		if err != nil {
			t.Fatalf("WriteSetup: %v", err)
		}
	})
}

func emptyCopy(t *testing.T) []byte {
	t.Helper()
	return databaseBytes(t, func(*sql.DB) {})
}

const (
	olderName = "vacant-20261201T000000Z.db"
	newerName = "vacant-20261202T000000Z.db"
)

func TestRestoreLeavesADatabaseWithContentAlone(t *testing.T) {
	rig := newRestoreRig(t, newFakeBucket(map[string][]byte{olderName: setupCopy(t, "bucket")}))
	if err := os.WriteFile(rig.path, []byte("kept"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	allowed := rig.restore()

	if !allowed || len(rig.bucket.calls) != 0 {
		t.Fatalf("allowed = %v, calls = %v; want uploads and no call", allowed, rig.bucket.calls)
	}
	info, err := os.Stat(rig.path)
	if err != nil || info.Size() != int64(len("kept")) {
		t.Fatalf("database = %v, %v; want it unchanged", info, err)
	}
	rig.assertLevels(t, 0, 0)
}

func TestRestoreTakesTheNewestCopyThatQualifies(t *testing.T) {
	cases := map[string][]byte{
		"empty database":     emptyCopy(t),
		"not a database":     []byte("this is not a SQLite database at all"),
		"truncated database": setupCopy(t, "newer")[:200],
		"foreign database":   foreignCopy(t),
		"no bytes":           {},
		"corrupt database":   patchedCopy(t, 100, 0xff),
		"failed integrity":   unsoundCopy(t),
	}
	for name, newest := range cases {
		t.Run(name, func(t *testing.T) {
			rig := newRestoreRig(t, newFakeBucket(map[string][]byte{
				olderName: setupCopy(t, "older"),
				newerName: newest,
			}))

			allowed := rig.restore()

			if !allowed {
				t.Fatalf("allowed = false; logs: %s", rig.logs)
			}
			rig.assertFolder(t, "vacant.db")
			rig.assertGuild(t, "older")
			rig.assertLevels(t, 0, 1)
			rig.assertSkipped(t, newerName)
		})
	}
}

func (r *restoreRig) assertSkipped(t *testing.T, names ...string) {
	t.Helper()
	got := r.logs.String()
	for _, name := range names {
		if n := strings.Count(got, `"file":"`+name+`"`); n != 1 {
			t.Errorf("lines naming %s = %d, want 1:\n%s", name, n, got)
		}
	}
}

func patchedCopy(t *testing.T, offset int, value byte) []byte {
	t.Helper()
	content := setupCopy(t, "newer")
	content[offset] = value
	return content
}

func unsoundCopy(t *testing.T) []byte {
	t.Helper()
	return databaseBytes(t, func(db *sql.DB) {
		execAll(t, db,
			"INSERT INTO setup (guild_id, forum_id, locale) VALUES ('newer', 'forum', 'en')",
			"CREATE TABLE checked (value)",
			"INSERT INTO checked VALUES (NULL)",
			"PRAGMA writable_schema = ON",
			"UPDATE sqlite_master SET sql = 'CREATE TABLE checked (value NOT NULL)' WHERE name = 'checked'")
	})
}

func TestRestoreFailsWhenACopyCannotBeChecked(t *testing.T) {
	const schemaFormatByte, unsupportedFormat = 47, 5
	bucket := newFakeBucket(map[string][]byte{
		olderName: setupCopy(t, "older"),
		newerName: patchedCopy(t, schemaFormatByte, unsupportedFormat),
	})
	rig := newRestoreRig(t, bucket)

	allowed := rig.restore()

	if allowed {
		t.Fatal("allowed = true, want uploads blocked")
	}
	rig.assertFolder(t, "vacant.db.upload-block")
	rig.assertLevels(t, 1, 1)
	if want := []string{newerName}; !slices.Equal(bucket.downloadNames, want) {
		t.Errorf("downloads = %v, want %v", bucket.downloadNames, want)
	}
	if !strings.Contains(rig.logs.String(), "unsupported file format") {
		t.Errorf("logs do not give the cause: %s", rig.logs)
	}
}

func foreignCopy(t *testing.T) []byte {
	t.Helper()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", storage.DSN(filepath.Join(dir, "copy.db")))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	execAll(t, db, "CREATE TABLE other (id)")
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	return readCopy(t, dir)
}

func execAll(t *testing.T, db *sql.DB, statements ...string) {
	t.Helper()
	for _, statement := range statements {
		result, err := db.ExecContext(context.Background(), statement)
		if err != nil || result == nil {
			t.Fatalf("exec: %v, %v", result, err)
		}
	}
}

func TestRestoreAcceptsACopyThatHoldsOnlyAJobIntoAnEmptyFile(t *testing.T) {
	jobs := databaseBytes(t, func(db *sql.DB) {
		repo := storage.NewJobRepository(db, testkit.NewFakeClock(restoreTime))
		job := testkit.ContractJob(t, "Backend Developer", "https://jobs.example/1")
		if err := repo.SaveJob(context.Background(), job); err != nil {
			t.Fatalf("SaveJob: %v", err)
		}
	})
	rig := newRestoreRig(t, newFakeBucket(map[string][]byte{olderName: jobs}))
	if err := os.WriteFile(rig.path, nil, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	allowed := rig.restore()

	if !allowed {
		t.Fatalf("allowed = false; logs: %s", rig.logs)
	}
	if got := countRows(t, openFile(t, rig.path), "job"); got != 1 {
		t.Fatalf("job rows = %d, want 1", got)
	}
}

func TestRestoreTakesTheNewestCopyOfTheLastPage(t *testing.T) {
	copies := map[string][]byte{}
	for _, day := range []string{"01", "02", "03", "04", "05"} {
		copies["vacant-202612"+day+"T000000Z.db"] = setupCopy(t, "day-"+day)
	}
	bucket := newFakeBucket(copies)
	bucket.pageSize = 2
	bucket.hidden = []string{"vacant-20261231T000000Z.db"}
	rig := newRestoreRig(t, bucket)

	rig.restore()

	rig.assertGuild(t, "day-05")
	if want := []string{"vacant-20261205T000000Z.db"}; !slices.Equal(bucket.downloadNames, want) {
		t.Fatalf("downloads = %v, want %v", bucket.downloadNames, want)
	}
}

func TestRestoredOlderSchemaIsMigratedAndKeepsItsData(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", storage.DSN(filepath.Join(dir, "copy.db")))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	statements := []string{}
	for _, name := range migrationFiles(t)[:3] {
		script, err := fs.ReadFile(os.DirFS("migrations"), filepath.Base(name))
		if err != nil {
			t.Fatalf("read migration: %v", err)
		}
		statements = append(statements, string(script))
	}
	statements = append(statements,
		"INSERT INTO setup (guild_id, forum_id, locale) VALUES ('old', 'forum', 'en')",
		"PRAGMA user_version = 3")
	execAll(t, db, statements...)
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	rig := newRestoreRig(t, newFakeBucket(map[string][]byte{olderName: readCopy(t, dir)}))

	rig.restore()

	opened := openFile(t, rig.path)
	if got, want := userVersion(t, opened), len(migrationFiles(t)); got != want {
		t.Fatalf("user_version = %d, want %d", got, want)
	}
	rig.assertGuild(t, "old")
}

func TestRestoreDoesNotApplyJournalFilesLeftBesideThePath(t *testing.T) {
	rig := newRestoreRig(t, newFakeBucket(map[string][]byte{olderName: setupCopy(t, "older")}))
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if err := os.WriteFile(rig.path+suffix, []byte("stale"), 0o600); err != nil {
			t.Fatalf("write: %v", err)
		}
	}

	rig.restore()

	rig.assertFolder(t, "vacant.db")
}

func TestRestoreFailureCreatesTheUploadBlock(t *testing.T) {
	cases := map[string]func(*fakeBucket){
		"bucket unreachable":     func(b *fakeBucket) { b.unreachable = true },
		"listing refused":        func(b *fakeBucket) { b.listStatus = http.StatusForbidden },
		"download cut":           func(b *fakeBucket) { b.cut = newerName },
		"download short":         func(b *fakeBucket) { b.short = newerName },
		"download refused":       func(b *fakeBucket) { b.downloadCode = http.StatusNotFound },
		"no download url":        func(b *fakeBucket) { b.downloadURL = "" },
		"unusable download url":  func(b *fakeBucket) { b.downloadURL = "://broken" },
		"unusable download path": func(b *fakeBucket) { b.downloadURL = "http://127.0.0.1/%zz" },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			bucket := newFakeBucket(map[string][]byte{
				olderName: setupCopy(t, "older"),
				newerName: setupCopy(t, "newer"),
			})
			breakIt(bucket)
			rig := newRestoreRig(t, bucket)

			allowed := rig.restore()

			if allowed {
				t.Fatal("allowed = true, want uploads blocked")
			}
			rig.assertFolder(t, "vacant.db.upload-block")
			rig.assertLevels(t, 1, 1)
			if len(bucket.downloadNames) > 1 {
				t.Errorf("downloads = %v, want no older copy tried", bucket.downloadNames)
			}
		})
	}
}

func TestRestoreFailsWhenTheCopyCannotBeWritten(t *testing.T) {
	rig := newRestoreRig(t, newFakeBucket(map[string][]byte{olderName: setupCopy(t, "older")}))
	temp := rig.path + ".restore-20261225T100000Z"
	if err := os.Mkdir(temp, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	allowed := rig.restore()

	if allowed {
		t.Fatal("allowed = true, want uploads blocked")
	}
	info, err := os.Stat(rig.path)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("database = %v, %v; want none", info, err)
	}
}

func TestRestoreBlocksUploadsWhenTheBlockCannotBeCreated(t *testing.T) {
	bucket := newFakeBucket(nil)
	bucket.unreachable = true
	rig := newRestoreRig(t, bucket)
	rig.path = filepath.Join(t.TempDir(), "missing", "vacant.db")

	allowed := rig.restore()

	if allowed {
		t.Fatal("allowed = true, want uploads blocked")
	}
	rig.assertLevels(t, 2, 0)
}

func TestRestoreWithoutAQualifyingCopyDoesNotBlock(t *testing.T) {
	cases := map[string]map[string][]byte{
		"no copy":           nil,
		"none that is good": {olderName: emptyCopy(t), newerName: []byte("garbage")},
	}
	for name, copies := range cases {
		t.Run(name, func(t *testing.T) {
			rig := newRestoreRig(t, newFakeBucket(copies))

			allowed := rig.restore()

			if !allowed {
				t.Fatal("allowed = false, want uploads")
			}
			rig.assertFolder(t)
			rig.assertLevels(t, 1, len(copies))
			for copyName := range copies {
				rig.assertSkipped(t, copyName)
			}
		})
	}
}

func TestRestoreKeepsAnExistingBlockWithoutAQualifyingCopy(t *testing.T) {
	for name, content := range map[string][]byte{"no database": nil, "database with content": []byte("x")} {
		t.Run(name, func(t *testing.T) {
			rig := newRestoreRig(t, newFakeBucket(nil))
			if content != nil {
				if err := os.WriteFile(rig.path, content, 0o600); err != nil {
					t.Fatalf("write: %v", err)
				}
			}
			if err := os.WriteFile(rig.blockPath(), nil, 0o600); err != nil {
				t.Fatalf("write: %v", err)
			}

			allowed := rig.restore()

			if allowed {
				t.Fatal("allowed = true, want uploads blocked")
			}
			info, err := os.Stat(rig.blockPath())
			if err != nil {
				t.Fatalf("block: %v, %v", info, err)
			}
			if !strings.Contains(rig.logs.String(), "vacant.db.upload-block") {
				t.Errorf("logs do not name the block: %s", rig.logs)
			}
		})
	}
}

func TestRestoreThatSucceedsDeletesTheBlock(t *testing.T) {
	rig := newRestoreRig(t, newFakeBucket(map[string][]byte{olderName: setupCopy(t, "older")}))
	if err := os.WriteFile(rig.blockPath(), nil, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	allowed := rig.restore()

	if !allowed {
		t.Fatalf("allowed = false; logs: %s", rig.logs)
	}
	rig.assertFolder(t, "vacant.db")
	rig.assertLevels(t, 0, 0)
}
