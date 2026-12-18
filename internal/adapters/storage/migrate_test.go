package storage

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"testing/fstest"
)

func memoryDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file::memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return db
}

func versionOf(t *testing.T, db *sql.DB) int {
	t.Helper()
	var version int
	if err := db.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	return version
}

func markers(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), "SELECT name FROM marker ORDER BY rowid")
	if err != nil {
		t.Fatalf("read markers: %v", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close rows: %v", err)
		}
	}()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan: %v", err)
		}
		out = append(out, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	return out
}

func tableExists(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()
	var count int
	query := "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?"
	if err := db.QueryRowContext(context.Background(), query, name).Scan(&count); err != nil {
		t.Fatalf("look for table %s: %v", name, err)
	}
	return count == 1
}

func file(sqlText string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(sqlText)}
}

func twoMigrations() fstest.MapFS {
	return fstest.MapFS{
		"0001_first.sql":  file("CREATE TABLE marker (name TEXT NOT NULL);\nINSERT INTO marker (name) VALUES ('one');"),
		"0002_second.sql": file("INSERT INTO marker (name) VALUES ('two');"),
	}
}

func TestApplyMigrationsRunsEveryFileInOrderAndSetsTheVersion(t *testing.T) {
	db := memoryDB(t)
	if err := applyMigrations(context.Background(), db, twoMigrations()); err != nil {
		t.Fatalf("applyMigrations: %v", err)
	}
	if got := markers(t, db); !slices.Equal(got, []string{"one", "two"}) {
		t.Fatalf("markers %v, want [one two]", got)
	}
	if got := versionOf(t, db); got != 2 {
		t.Fatalf("user_version %d, want 2", got)
	}
}

func TestApplyMigrationsSkipsTheOnesAlreadyApplied(t *testing.T) {
	db := memoryDB(t)
	first := fstest.MapFS{"0001_first.sql": twoMigrations()["0001_first.sql"]}
	if err := applyMigrations(context.Background(), db, first); err != nil {
		t.Fatalf("first run: %v", err)
	}
	for range 2 {
		if err := applyMigrations(context.Background(), db, twoMigrations()); err != nil {
			t.Fatalf("later run: %v", err)
		}
	}
	if got := markers(t, db); !slices.Equal(got, []string{"one", "two"}) {
		t.Fatalf("markers %v, want [one two] with no repeat", got)
	}
	if got := versionOf(t, db); got != 2 {
		t.Fatalf("user_version %d, want 2", got)
	}
}

func TestApplyMigrationsRollsBackAFailingFileWithItsVersion(t *testing.T) {
	db := memoryDB(t)
	migrations := twoMigrations()
	migrations["0003_broken.sql"] = file("CREATE TABLE half (x INTEGER);\nSELECT * FROM no_such_table;")
	err := applyMigrations(context.Background(), db, migrations)
	if err == nil {
		t.Fatal("a failing migration did not fail the run")
	}
	if got := versionOf(t, db); got != 2 {
		t.Fatalf("user_version %d, want 2: the failing file must not count", got)
	}
	if tableExists(t, db, "half") {
		t.Fatal("the failing migration left a table behind")
	}
	if got := markers(t, db); !slices.Equal(got, []string{"one", "two"}) {
		t.Fatalf("markers %v, want the first two files kept", got)
	}
}

func TestApplyMigrationsNamesTheFailingFile(t *testing.T) {
	db := memoryDB(t)
	err := applyMigrations(context.Background(), db, fstest.MapFS{"0001_broken.sql": file("NOT SQL AT ALL;")})
	if err == nil || !errors.Is(err, ErrMigrationFailed) {
		t.Fatalf("error %v, want ErrMigrationFailed", err)
	}
}

func TestApplyMigrationsRejectsAnInvalidSet(t *testing.T) {
	cases := []struct {
		name string
		fs   fstest.MapFS
	}{
		{"no file", fstest.MapFS{}},
		{"only other files", fstest.MapFS{"README.md": file("notes")}},
		{"a gap in the numbers", fstest.MapFS{"0001_a.sql": file("SELECT 1;"), "0003_c.sql": file("SELECT 1;")}},
		{"numbers that do not start at one", fstest.MapFS{"0002_b.sql": file("SELECT 1;")}},
		{"the same number twice", fstest.MapFS{"0001_a.sql": file("SELECT 1;"), "0001_b.sql": file("SELECT 1;")}},
		{"a name without a number", fstest.MapFS{"init.sql": file("SELECT 1;")}},
		{"a number that is too short", fstest.MapFS{"1_init.sql": file("SELECT 1;")}},
		{"a name without a description", fstest.MapFS{"0001.sql": file("SELECT 1;")}},
		{"capital letters in the name", fstest.MapFS{"0001_Init.sql": file("SELECT 1;")}},
		{"an empty file", fstest.MapFS{"0001_empty.sql": file("  \n")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := memoryDB(t)
			err := applyMigrations(context.Background(), db, c.fs)
			if !errors.Is(err, ErrInvalidMigrations) {
				t.Fatalf("error %v, want ErrInvalidMigrations", err)
			}
			if got := versionOf(t, db); got != 0 {
				t.Fatalf("user_version %d, want 0: nothing may run", got)
			}
		})
	}
}

func TestApplyMigrationsRefusesADatabaseNewerThanTheBinary(t *testing.T) {
	db := memoryDB(t)
	setVersion, err := db.ExecContext(context.Background(), "PRAGMA user_version = 7")
	if err != nil || setVersion == nil {
		t.Fatalf("set version: %v", err)
	}
	err = applyMigrations(context.Background(), db, twoMigrations())
	if !errors.Is(err, ErrDatabaseNewer) {
		t.Fatalf("error %v, want ErrDatabaseNewer", err)
	}
	if got := versionOf(t, db); got != 7 {
		t.Fatalf("user_version %d, want 7 unchanged", got)
	}
}

func TestApplyMigrationsStopsOnACancelledContext(t *testing.T) {
	db := memoryDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := applyMigrations(ctx, db, twoMigrations()); !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v, want context.Canceled", err)
	}
	if tableExists(t, db, "marker") {
		t.Fatal("a cancelled run applied a migration")
	}
}

func TestApplyMigrationsFailsWhenTheDatabaseIsClosed(t *testing.T) {
	db := memoryDB(t)
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := applyMigrations(context.Background(), db, twoMigrations()); err == nil {
		t.Fatal("a closed database was migrated")
	}
}

func foreignKeyDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return db
}

func firstMigrationOnly(t *testing.T) fstest.MapFS {
	t.Helper()
	data, err := embeddedMigrations.ReadFile("migrations/0001_jobs_and_rejections.sql")
	if err != nil {
		t.Fatalf("read first migration: %v", err)
	}
	return fstest.MapFS{"0001_jobs_and_rejections.sql": &fstest.MapFile{Data: data}}
}

func execAll(t *testing.T, db *sql.DB, statements ...string) {
	t.Helper()
	for _, statement := range statements {
		result, err := db.ExecContext(context.Background(), statement)
		if err != nil {
			t.Fatalf("exec %q: %v", statement, err)
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			t.Fatalf("exec %q: %d rows, error %v, want 1", statement, n, err)
		}
	}
}

func oldJob(fingerprint, threadID, workModel, country, scope, countries, stack string) string {
	return "INSERT INTO job (fingerprint, title, company, source_name, source_url, contract_type, work_model, area," +
		" level, salary_kind, country, remote_scope, remote_countries, language, stack_languages, published_at," +
		" state, thread_id) VALUES ('" + fingerprint + "', 'Backend Engineer', 'Acme', 'fixture', 'http://127.0.0.1/" +
		fingerprint + "', 'employee', '" + workModel + "', 'backend', 'mid', 'none', " + country + ", " + scope + ", " +
		countries + ", 'pt', '" + stack + "', 1797000000, 'published', '" + threadID + "')"
}

func textRows(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), query)
	if err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close rows: %v", err)
		}
	}()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatalf("scan: %v", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	return out
}

func TestMigrateMovesTheListsOfExistingJobsIntoChildRows(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := context.Background()
	if err := applyMigrations(ctx, db, firstMigrationOnly(t)); err != nil {
		t.Fatalf("first version: %v", err)
	}
	execAll(t, db,
		oldJob("none", "1", "onsite", "'BR'", "NULL", "NULL", ""),
		oldJob("one", "2", "remote", "NULL", "'countries'", "'BR'", "Go"),
		oldJob("many", "3", "remote", "NULL", "'countries'", "'BR,AR,CL'", "SQL,Java,C++"),
		oldJob("world", "4", "remote", "NULL", "'worldwide'", "NULL", "Go,Go"),
	)
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if got := textRows(t, db, "SELECT fingerprint FROM job ORDER BY 1"); !slices.Equal(got, []string{"many", "none", "one", "world"}) {
		t.Fatalf("jobs %v, want all four kept", got)
	}
	languages := "SELECT fingerprint || '=' || language FROM stack_language ORDER BY 1"
	wantLanguages := []string{"many=C++", "many=Java", "many=SQL", "one=Go", "world=Go"}
	if got := textRows(t, db, languages); !slices.Equal(got, wantLanguages) {
		t.Fatalf("stack languages %v, want %v", got, wantLanguages)
	}
	countries := "SELECT fingerprint || '=' || country FROM remote_country ORDER BY 1"
	wantCountries := []string{"many=AR", "many=BR", "many=CL", "one=BR"}
	if got := textRows(t, db, countries); !slices.Equal(got, wantCountries) {
		t.Fatalf("remote countries %v, want %v", got, wantCountries)
	}
	if got := versionOf(t, db); got < 2 {
		t.Fatalf("user_version %d, want at least 2", got)
	}
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	if got := textRows(t, db, languages); !slices.Equal(got, wantLanguages) {
		t.Fatalf("stack languages after a second run %v, want %v", got, wantLanguages)
	}
}

func TestMigrateMergesRepeatedRejectionsIntoTheNewestOne(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := context.Background()
	if err := applyMigrations(ctx, db, firstMigrationOnly(t)); err != nil {
		t.Fatalf("first version: %v", err)
	}
	insertRejection := "INSERT INTO rejection (source_name, source_url, reason, rejected_at) VALUES "
	execAll(t, db,
		insertRejection+"('a', 'http://127.0.0.1/1', 'area-missing', 100)",
		insertRejection+"('a', 'http://127.0.0.1/1', 'area-missing', 300)",
		insertRejection+"('a', 'http://127.0.0.1/1', 'area-missing', 200)",
		insertRejection+"('a', 'http://127.0.0.1/1', 'level-missing', 50)",
		insertRejection+"('b', 'http://127.0.0.1/1', 'area-missing', 70)",
	)
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	want := []string{"a|area-missing=300", "a|level-missing=50", "b|area-missing=70"}
	got := textRows(t, db, "SELECT source_name || '|' || reason || '=' || rejected_at FROM rejection ORDER BY 1")
	if !slices.Equal(got, want) {
		t.Fatalf("rejections %v, want %v", got, want)
	}
}

func TestApplyMigrationsRefusesAForeignKeyViolationLeftByAFile(t *testing.T) {
	db := memoryDB(t)
	err := applyMigrations(context.Background(), db, fstest.MapFS{
		"0001_orphan.sql": file("CREATE TABLE parent (id INTEGER PRIMARY KEY);\n" +
			"CREATE TABLE child (parent_id INTEGER REFERENCES parent (id));\n" +
			"INSERT INTO child (parent_id) VALUES (9);"),
	})
	if !errors.Is(err, ErrMigrationFailed) {
		t.Fatalf("error %v, want ErrMigrationFailed", err)
	}
	if got := versionOf(t, db); got != 0 {
		t.Fatalf("user_version %d, want 0", got)
	}
	if tableExists(t, db, "child") {
		t.Fatal("the failing migration left a table behind")
	}
}
