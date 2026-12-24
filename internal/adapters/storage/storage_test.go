package storage_test

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"vacant/internal/adapters/storage"
	"vacant/internal/domain"
)

func openMemory(t *testing.T) *sql.DB {
	t.Helper()
	db, err := storage.Open(context.Background(), "file::memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return db
}

func migrationFiles(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir("migrations")
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	var names []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	return names
}

func scanStrings(t *testing.T, db *sql.DB, query string) []string {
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
			t.Fatalf("scan %q: %v", query, err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows %q: %v", query, err)
	}
	return out
}

func userVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var version int
	if err := db.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	return version
}

func schemaSnapshot(t *testing.T, db *sql.DB) string {
	t.Helper()
	rows := scanStrings(t, db,
		"SELECT type || ' ' || name || ' ' || coalesce(sql, '') FROM sqlite_master ORDER BY type, name")
	return strings.Join(rows, "\n")
}

func countRows(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func insert(db *sql.DB, table string, row map[string]any) error {
	columns := slices.Sorted(maps.Keys(row))
	marks := strings.TrimSuffix(strings.Repeat("?,", len(columns)), ",")
	args := make([]any, len(columns))
	for i, column := range columns {
		args[i] = row[column]
	}
	var query strings.Builder
	query.WriteString("INSERT INTO ")
	query.WriteString(table)
	query.WriteString(" (")
	query.WriteString(strings.Join(columns, ","))
	query.WriteString(") VALUES (")
	query.WriteString(marks)
	query.WriteString(")")
	result, err := db.ExecContext(context.Background(), query.String(), args...)
	if err != nil {
		return fmt.Errorf("insert into %s: %w", table, err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("insert into %s: rows affected: %w", table, err)
	}
	if n != 1 {
		return fmt.Errorf("insert into %s: %d rows affected", table, n)
	}
	return nil
}

func jobRow() map[string]any {
	return map[string]any{
		"fingerprint":     "fingerprint-1",
		"title":           "Backend Engineer",
		"company":         "Acme",
		"source_name":     "fixture",
		"source_url":      "http://127.0.0.1/jobs/1",
		"apply_link":      "",
		"summary":         "A short excerpt",
		"contract_type":   "employee",
		"work_model":      "onsite",
		"area":            "backend",
		"level":           "mid",
		"salary_kind":     "fixed",
		"salary_currency": "BRL",
		"salary_min":      900000,
		"salary_max":      900000,
		"salary_period":   "month",
		"country":         "BR",
		"language":        "pt",
		"published_at":    1797000000,
		"state":           "published",
		"thread_id":       "1001",
	}
}

func TestOpenCreatesTheSchemaOfAnEmptyDatabase(t *testing.T) {
	db := openMemory(t)
	tables := scanStrings(t, db, "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	for _, want := range []string{"job", "rejection"} {
		if !slices.Contains(tables, want) {
			t.Errorf("tables %v lack %s", tables, want)
		}
	}
	if got, want := userVersion(t, db), len(migrationFiles(t)); got != want {
		t.Fatalf("user_version %d, want %d, the number of migration files", got, want)
	}
}

func TestOpenKeepsOneConnection(t *testing.T) {
	if got := openMemory(t).Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("MaxOpenConnections %d, want 1", got)
	}
}

func TestMigrateASecondTimeChangesNothing(t *testing.T) {
	db := openMemory(t)
	if err := insert(db, "job", jobRow()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	schema, version := schemaSnapshot(t, db), userVersion(t, db)

	if err := storage.Migrate(context.Background(), db); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	if got := schemaSnapshot(t, db); got != schema {
		t.Fatalf("schema changed:\n%s\nwant\n%s", got, schema)
	}
	if got := userVersion(t, db); got != version {
		t.Fatalf("user_version %d, want %d", got, version)
	}
	if got := countRows(t, db, "job"); got != 1 {
		t.Fatalf("%d jobs after the second run, want 1", got)
	}
}

func TestDSNOpensOneFileWhateverTheNameHolds(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"plain.db", "with space.db", "what?_pragma=query_only(1).db", "frag#ment.db", "100%.db"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name)
			db, err := storage.Open(context.Background(), storage.DSN(path))
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			if err := insert(db, "job", jobRow()); err != nil {
				t.Errorf("a parameter of the name changed the database: %v", err)
			}
			if err := db.Close(); err != nil {
				t.Fatalf("close: %v", err)
			}
			if info, err := os.Stat(path); err != nil || info.IsDir() {
				t.Errorf("the file %q was not created: %v", name, err)
			}
		})
	}
}

func TestDSNOpensARelativePath(t *testing.T) {
	t.Chdir(t.TempDir())
	db, err := storage.Open(context.Background(), storage.DSN("vacant.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if info, err := os.Stat("vacant.db"); err != nil || info.IsDir() {
		t.Errorf("vacant.db was not created: %v", err)
	}
}

func TestRestartKeepsTheStoredJobs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vacant.db")
	ctx := context.Background()

	first, err := storage.Open(ctx, path)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	if err := insert(first, "job", jobRow()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	version := userVersion(t, first)
	if err := first.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	second, err := storage.Open(ctx, path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	t.Cleanup(func() {
		if err := second.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	if got := countRows(t, second, "job"); got != 1 {
		t.Fatalf("%d jobs after the restart, want 1", got)
	}
	if got := userVersion(t, second); got != version {
		t.Fatalf("user_version %d after the restart, want %d", got, version)
	}
	if got := scanStrings(t, second, "SELECT thread_id FROM job"); !slices.Equal(got, []string{"1001"}) {
		t.Fatalf("thread ids %v, want [1001]", got)
	}
}

func TestNoColumnHoldsThePostingText(t *testing.T) {
	db := openMemory(t)
	forbidden := []string{"body", "description", "content", "text", "html", "posting", "raw", "full"}
	for _, table := range []string{"job", "rejection"} {
		columns := scanStrings(t, db, "SELECT name FROM pragma_table_info('"+table+"')")
		if len(columns) == 0 {
			t.Fatalf("table %s has no column", table)
		}
		for _, column := range columns {
			for _, word := range forbidden {
				if strings.Contains(column, word) {
					t.Errorf("%s.%s may hold the posting text", table, column)
				}
			}
		}
	}
}

func TestSummaryIsBoundedAtTheExcerptSize(t *testing.T) {
	db := openMemory(t)
	atBound := jobRow()
	atBound["summary"] = strings.Repeat("a", 1500)
	if err := insert(db, "job", atBound); err != nil {
		t.Fatalf("a summary of 1500 characters: %v", err)
	}
	overBound := jobRow()
	overBound["fingerprint"], overBound["thread_id"] = "fingerprint-2", "1002"
	overBound["summary"] = strings.Repeat("a", 1501)
	if err := insert(db, "job", overBound); err == nil {
		t.Fatal("a summary of 1501 characters was stored")
	}
}

func TestJobTableEnforcesTheShapeOfAJob(t *testing.T) {
	cases := []struct {
		name   string
		change func(row map[string]any)
		valid  bool
	}{
		{"onsite job with a fixed salary", func(map[string]any) {}, true},
		{"pending job without a thread id", func(r map[string]any) {
			r["state"], r["thread_id"] = "pending", nil
		}, true},
		{"remote worldwide job without salary", func(r map[string]any) {
			r["work_model"], r["country"], r["remote_scope"] = "remote", nil, "worldwide"
			r["salary_kind"], r["salary_currency"], r["salary_min"], r["salary_max"], r["salary_period"] = "none", nil, nil, nil, nil
		}, true},
		{"remote job for a region", func(r map[string]any) {
			r["work_model"], r["country"], r["remote_scope"], r["remote_region"] = "remote", nil, "region", "latam"
		}, true},
		{"remote job for countries", func(r map[string]any) {
			r["work_model"], r["country"], r["remote_scope"] = "remote", nil, "countries"
		}, true},
		{"salary range", func(r map[string]any) {
			r["salary_kind"], r["salary_min"], r["salary_max"] = "range", 900000, 1200000
		}, true},
		{"classic post", func(r map[string]any) { r["classic_post"] = 1 }, true},
		{"classic post without a thread id", func(r map[string]any) {
			r["state"], r["thread_id"], r["classic_post"] = "pending", nil, 1
		}, false},
		{"classic post that is not a flag", func(r map[string]any) { r["classic_post"] = 2 }, false},
		{"unknown state", func(r map[string]any) { r["state"] = "gone" }, false},
		{"published without a thread id", func(r map[string]any) { r["thread_id"] = nil }, false},
		{"pending with a thread id", func(r map[string]any) { r["state"] = "pending" }, false},
		{"unknown salary kind", func(r map[string]any) { r["salary_kind"] = "hourly" }, false},
		{"salary none with a figure", func(r map[string]any) { r["salary_kind"] = "none" }, false},
		{"fixed salary without a currency", func(r map[string]any) { r["salary_currency"] = nil }, false},
		{"fixed salary without a period", func(r map[string]any) { r["salary_period"] = nil }, false},
		{"unknown salary period", func(r map[string]any) { r["salary_period"] = "week" }, false},
		{"fixed salary without a maximum", func(r map[string]any) { r["salary_max"] = nil }, false},
		{"fixed salary with two amounts", func(r map[string]any) { r["salary_max"] = 900001 }, false},
		{"range without a maximum", func(r map[string]any) {
			r["salary_kind"], r["salary_max"] = "range", nil
		}, false},
		{"range with equal amounts", func(r map[string]any) { r["salary_kind"] = "range" }, false},
		{"range with the minimum over the maximum", func(r map[string]any) {
			r["salary_kind"], r["salary_min"], r["salary_max"] = "range", 1200000, 900000
		}, false},
		{"no location on onsite job", func(r map[string]any) { r["country"] = nil }, true},
		{"no location on remote job", func(r map[string]any) { r["work_model"], r["country"] = "remote", nil }, true},
		{"no contract, level, work model or location", func(r map[string]any) {
			r["contract_type"], r["work_model"], r["level"], r["country"] = nil, nil, nil, nil
		}, true},
		{"no work model with a country", func(r map[string]any) { r["work_model"] = nil }, true},
		{"no work model with a remote scope", func(r map[string]any) {
			r["work_model"], r["country"], r["remote_scope"] = nil, nil, "worldwide"
		}, false},
		{"a country and a remote scope", func(r map[string]any) { r["remote_scope"] = "worldwide" }, false},
		{"unknown remote scope", func(r map[string]any) { r["country"], r["remote_scope"] = nil, "galaxy" }, false},
		{"region scope without a region", func(r map[string]any) { r["country"], r["remote_scope"] = nil, "region" }, false},
		{"countries scope with a region", func(r map[string]any) {
			r["work_model"], r["country"], r["remote_scope"], r["remote_region"] = "remote", nil, "countries", "latam"
		}, false},
		{"remote job with a country", func(r map[string]any) { r["work_model"] = "remote" }, false},
		{"hybrid job without a country", func(r map[string]any) {
			r["work_model"], r["country"], r["remote_scope"] = "hybrid", nil, "worldwide"
		}, false},
		{"unknown contract type", func(r map[string]any) { r["contract_type"] = "volunteer" }, false},
		{"unknown work model", func(r map[string]any) { r["work_model"] = "moon" }, false},
		{"unknown area", func(r map[string]any) { r["area"] = "alchemy" }, false},
		{"unknown level", func(r map[string]any) { r["level"] = "wizard" }, false},
		{"unknown remote region", func(r map[string]any) {
			r["work_model"], r["country"], r["remote_scope"], r["remote_region"] = "remote", nil, "region", "emea"
		}, false},
		{"zero salary figure", func(r map[string]any) { r["salary_min"], r["salary_max"] = 0, 0 }, false},
		{"negative salary figure", func(r map[string]any) { r["salary_min"], r["salary_max"] = -5, -5 }, false},
		{"title of 150 characters", func(r map[string]any) { r["title"] = strings.Repeat("a", 150) }, true},
		{"title of 151 characters", func(r map[string]any) { r["title"] = strings.Repeat("a", 151) }, false},
		{"company of 100 characters", func(r map[string]any) { r["company"] = strings.Repeat("a", 100) }, true},
		{"company of 101 characters", func(r map[string]any) { r["company"] = strings.Repeat("a", 101) }, false},
		{"source name of 40 characters", func(r map[string]any) { r["source_name"] = strings.Repeat("a", 40) }, true},
		{"source name of 41 characters", func(r map[string]any) { r["source_name"] = strings.Repeat("a", 41) }, false},
		{"source link of 300 characters", func(r map[string]any) { r["source_url"] = strings.Repeat("a", 300) }, true},
		{"source link of 301 characters", func(r map[string]any) { r["source_url"] = strings.Repeat("a", 301) }, false},
		{"source link that is not ASCII", func(r map[string]any) { r["source_url"] = "http://127.0.0.1/vagas/" + string(rune(0xe7)) }, false},
		{"apply link of 400 characters", func(r map[string]any) { r["apply_link"] = strings.Repeat("a", 400) }, true},
		{"apply link of 401 characters", func(r map[string]any) { r["apply_link"] = strings.Repeat("a", 401) }, false},
		{"apply link that is not ASCII", func(r map[string]any) { r["apply_link"] = "http://127.0.0.1/" + string(rune(0xe3)) }, false},
		{"worldwide scope with a region", func(r map[string]any) {
			r["country"], r["remote_scope"], r["remote_region"] = nil, "worldwide", "latam"
		}, false},
		{"missing title", func(r map[string]any) { r["title"] = nil }, false},
		{"missing published time", func(r map[string]any) { r["published_at"] = nil }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			row := jobRow()
			c.change(row)
			err := insert(openMemory(t), "job", row)
			if c.valid && err != nil {
				t.Fatalf("a valid row was refused: %v", err)
			}
			if !c.valid && err == nil {
				t.Fatal("an invalid row was stored")
			}
		})
	}
}

func TestJobTableKeepsEveryFingerprintAndThreadOnce(t *testing.T) {
	db := openMemory(t)
	if err := insert(db, "job", jobRow()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	sameFingerprint := jobRow()
	sameFingerprint["thread_id"] = "1002"
	if err := insert(db, "job", sameFingerprint); err == nil {
		t.Fatal("a second job with the same fingerprint was stored")
	}
	sameThread := jobRow()
	sameThread["fingerprint"] = "fingerprint-2"
	if err := insert(db, "job", sameThread); err == nil {
		t.Fatal("a second job with the same thread id was stored")
	}
}

func TestRejectionTableStoresTheReasonWithoutThePosting(t *testing.T) {
	db := openMemory(t)
	row := map[string]any{
		"source_name": "fixture",
		"source_url":  "http://127.0.0.1/jobs/2",
		"reason":      "area-missing",
		"rejected_at": 1797000000,
	}
	if err := insert(db, "rejection", row); err != nil {
		t.Fatalf("a valid rejection was refused: %v", err)
	}
	if err := insert(db, "rejection", row); err == nil {
		t.Fatal("the same source, link and reason was stored twice")
	}
	another := maps.Clone(row)
	another["reason"] = "level-missing"
	if err := insert(db, "rejection", another); err != nil {
		t.Fatalf("the same posting rejected for another reason was refused: %v", err)
	}
	for _, reason := range []string{"", "Area-Missing", "area_missing", "area missing", "area-1"} {
		bad := maps.Clone(row)
		bad["reason"] = reason
		if err := insert(db, "rejection", bad); err == nil {
			t.Fatalf("a rejection with the reason %q was stored", reason)
		}
	}
	missing := maps.Clone(row)
	delete(missing, "rejected_at")
	if err := insert(db, "rejection", missing); err == nil {
		t.Fatal("a rejection without a time was stored")
	}
}

func TestOpenTurnsForeignKeysOnForEveryConnection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vacant.db")
	db, err := storage.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	for round := range 3 {
		if got := scanStrings(t, db, "SELECT foreign_keys FROM pragma_foreign_keys"); !slices.Equal(got, []string{"1"}) {
			t.Fatalf("round %d: foreign_keys %v, want [1]", round, got)
		}
		db.SetMaxIdleConns(0)
		db.SetMaxIdleConns(2)
	}
}

func TestChildTablesRefuseAJobThatDoesNotExist(t *testing.T) {
	db := openMemory(t)
	if err := insert(db, "stack_language", map[string]any{"fingerprint": "missing", "language": "Go"}); err == nil {
		t.Fatal("a stack language of a missing job was stored")
	}
	if err := insert(db, "remote_country", map[string]any{"fingerprint": "missing", "country": "BR"}); err == nil {
		t.Fatal("a remote country of a missing job was stored")
	}
}

func TestChildTablesKeepASetOfValuesPerJob(t *testing.T) {
	db := openMemory(t)
	if err := insert(db, "job", jobRow()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	for _, language := range []string{"Go", "SQL", "C", "C++"} {
		if err := insert(db, "stack_language", map[string]any{"fingerprint": "fingerprint-1", "language": language}); err != nil {
			t.Fatalf("stack language %s: %v", language, err)
		}
	}
	if err := insert(db, "stack_language", map[string]any{"fingerprint": "fingerprint-1", "language": "Go"}); err == nil {
		t.Fatal("a stack language was stored twice for one job")
	}
	for _, country := range []string{"BR", "AR"} {
		if err := insert(db, "remote_country", map[string]any{"fingerprint": "fingerprint-1", "country": country}); err != nil {
			t.Fatalf("remote country %s: %v", country, err)
		}
	}
	if err := insert(db, "remote_country", map[string]any{"fingerprint": "fingerprint-1", "country": "BR"}); err == nil {
		t.Fatal("a remote country was stored twice for one job")
	}
}

func TestDeletingAJobRemovesItsChildRows(t *testing.T) {
	db := openMemory(t)
	if err := insert(db, "job", jobRow()); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := insert(db, "stack_language", map[string]any{"fingerprint": "fingerprint-1", "language": "Go"}); err != nil {
		t.Fatalf("seed language: %v", err)
	}
	if err := insert(db, "remote_country", map[string]any{"fingerprint": "fingerprint-1", "country": "BR"}); err != nil {
		t.Fatalf("seed country: %v", err)
	}
	deleted, err := db.ExecContext(context.Background(), "DELETE FROM job")
	if err != nil {
		t.Fatalf("delete job: %v", err)
	}
	if n, err := deleted.RowsAffected(); err != nil || n != 1 {
		t.Fatalf("deleted %d jobs, error %v, want 1", n, err)
	}
	for _, table := range []string{"stack_language", "remote_country"} {
		if got := countRows(t, db, table); got != 0 {
			t.Errorf("%d rows left in %s after the job was deleted", got, table)
		}
	}
}

func TestChildTablesHaveAnIndexForTheSearchFilter(t *testing.T) {
	db := openMemory(t)
	cases := map[string]string{"stack_language": "language", "remote_country": "country"}
	for table, column := range cases {
		query := "SELECT ii.name FROM pragma_index_list('" + table + "') il, pragma_index_info(il.name) ii WHERE ii.seqno = 0"
		if got := scanStrings(t, db, query); !slices.Contains(got, column) {
			t.Errorf("%s has no index that starts at %s: %v", table, column, got)
		}
	}
}

func TestJobTableHasNoListColumns(t *testing.T) {
	db := openMemory(t)
	columns := scanStrings(t, db, "SELECT name FROM pragma_table_info('job')")
	for _, gone := range []string{"stack_languages", "remote_countries"} {
		if slices.Contains(columns, gone) {
			t.Errorf("job still has the column %s", gone)
		}
	}
}

func catalogValues[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = string(value)
	}
	return out
}

func TestJobCatalogChecksMatchTheDomainCatalogs(t *testing.T) {
	remote := func(r map[string]any) {
		r["work_model"], r["country"], r["remote_scope"] = "remote", nil, "worldwide"
	}
	cases := []struct {
		name   string
		values []string
		set    func(row map[string]any, value string)
	}{
		{"contract type", catalogValues(domain.ContractTypes()), func(r map[string]any, v string) { r["contract_type"] = v }},
		{"work model", catalogValues(domain.WorkModels()), func(r map[string]any, v string) {
			r["work_model"] = v
			if v == string(domain.WorkModelRemote) {
				remote(r)
			}
		}},
		{"area", catalogValues(domain.Areas()), func(r map[string]any, v string) { r["area"] = v }},
		{"level", catalogValues(domain.Levels()), func(r map[string]any, v string) { r["level"] = v }},
		{"remote region", catalogValues(domain.Regions()), func(r map[string]any, v string) {
			remote(r)
			r["remote_scope"], r["remote_region"] = "region", v
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if len(c.values) == 0 {
				t.Fatal("the domain catalog is empty")
			}
			db := openMemory(t)
			for i, value := range c.values {
				row := jobRow()
				row["fingerprint"], row["thread_id"] = fmt.Sprintf("fingerprint-%d", i), fmt.Sprintf("thread-%d", i)
				c.set(row, value)
				if err := insert(db, "job", row); err != nil {
					t.Errorf("the domain value %q was refused: %v", value, err)
				}
			}
			outside := jobRow()
			outside["fingerprint"], outside["thread_id"] = "fingerprint-outside", "thread-outside"
			c.set(outside, "outside-the-catalog")
			if err := insert(db, "job", outside); err == nil {
				t.Error("a value outside the domain catalog was stored")
			}
		})
	}
}

func TestMigrationsNeverReadTheClock(t *testing.T) {
	files := migrationFiles(t)
	if len(files) == 0 {
		t.Fatal("no migration file")
	}
	for _, name := range files {
		data, err := fs.ReadFile(os.DirFS("migrations"), name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		sqlText := strings.ToLower(string(data))
		for _, banned := range []string{"datetime(", "current_timestamp", "current_date", "current_time", "'now'", "unixepoch(", "julianday("} {
			if strings.Contains(sqlText, banned) {
				t.Errorf("%s reads the clock with %s", name, banned)
			}
		}
	}
}
