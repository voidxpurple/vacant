package storage_test

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

const (
	countedDay = "2026-12-02"
	nextDay    = "2026-12-03"
)

type countRig struct {
	db      *sql.DB
	clock   *testkit.FakeClock
	jobs    *storage.JobRepository
	filters *storage.MemberFilterRepository
}

func newCountRig(t *testing.T) countRig {
	t.Helper()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 23, 0, 0, 0, time.UTC))
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	return countRig{
		db:      db,
		clock:   clock,
		jobs:    storage.NewJobRepository(db, clock),
		filters: storage.NewMemberFilterRepository(db, clock),
	}
}

func (r countRig) subscribe(t *testing.T, userIDs ...string) {
	t.Helper()
	for _, userID := range userIDs {
		if err := r.filters.ReplaceAreas(t.Context(), userID, []domain.Area{domain.AreaBackend}); err != nil {
			t.Fatalf("ReplaceAreas %s: %v", userID, err)
		}
	}
}

func (r countRig) savedJob(t *testing.T, sourceURL string) domain.Fingerprint {
	t.Helper()
	job := testkit.ContractJob(t, "Backend Engineer", sourceURL)
	if err := r.jobs.SaveJob(t.Context(), job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	return job.Fingerprint()
}

func (r countRig) settle(t *testing.T, userID string, fingerprint domain.Fingerprint, outcome app.DMOutcome) {
	t.Helper()
	if err := r.filters.SettlePendingDM(t.Context(), userID, fingerprint, outcome); err != nil {
		t.Fatalf("SettlePendingDM %s: %v", userID, err)
	}
}

func (r countRig) assertClosed(t *testing.T, members int, want app.NotificationCounts) {
	t.Helper()
	got, closed, err := r.filters.CloseCountDay(t.Context(), want.Day, members)
	if err != nil || !closed || got != want {
		t.Fatalf("CloseCountDay(%s) = %+v, %v, %v; want %+v closed", want.Day, got, closed, err, want)
	}
}

func TestNotificationsAreCountedOnTheDayTheyHappen(t *testing.T) {
	r := newCountRig(t)
	r.subscribe(t, "member-1", "member-2")
	published := r.savedJob(t, "https://jobs.example/1")
	testkit.MustRecordThread(t, r.jobs, published, "thread-1")
	r.settle(t, "member-1", published, app.DMDelivered)

	r.clock.Advance(2 * time.Hour)
	listed := r.savedJob(t, "https://jobs.example/2")
	if queued, err := r.jobs.RecordListed(t.Context(), listed); err != nil || queued != 2 {
		t.Fatalf("RecordListed = %d, %v; want 2 queued", queued, err)
	}
	r.settle(t, "member-2", published, app.DMRefused)
	r.settle(t, "member-1", listed, app.DMDelivered)
	r.settle(t, "member-2", listed, app.DMDelivered)

	pending, err := r.filters.PendingDMs(t.Context())
	if err != nil || len(pending) != 0 {
		t.Fatalf("PendingDMs = %+v, %v; want every settled entry removed", pending, err)
	}
	r.assertClosed(t, 2, app.NotificationCounts{Day: countedDay, Members: 2, Queued: 2, Delivered: 1})
	r.assertClosed(t, 2, app.NotificationCounts{Day: nextDay, Members: 2, Queued: 2, Delivered: 2, Refused: 1})
}

func TestADuplicateThreadAndAnExpiredEntryCountNothingMore(t *testing.T) {
	r := newCountRig(t)
	r.subscribe(t, "member-1")
	fingerprint := r.savedJob(t, "https://jobs.example/1")
	testkit.MustRecordThread(t, r.jobs, fingerprint, "thread-1")
	testkit.MustRecordThread(t, r.jobs, fingerprint, "thread-1")
	if err := r.filters.RemovePendingDM(t.Context(), "member-1", fingerprint); err != nil {
		t.Fatalf("RemovePendingDM: %v", err)
	}

	r.assertClosed(t, 1, app.NotificationCounts{Day: countedDay, Members: 1, Queued: 1})
}

func TestADayClosesOnceAlsoWhenNothingWasCounted(t *testing.T) {
	r := newCountRig(t)
	r.assertClosed(t, 3, app.NotificationCounts{Day: countedDay, Members: 3})

	got, closed, err := r.filters.CloseCountDay(t.Context(), countedDay, 9)
	if err != nil || closed || got != (app.NotificationCounts{}) {
		t.Fatalf("second CloseCountDay = %+v, %v, %v; want not closed again", got, closed, err)
	}
	stored := queryInt(t, r.db, "SELECT members FROM notification_day WHERE day = '"+countedDay+"'")
	if stored != 3 {
		t.Fatalf("stored members = %d, want the first count kept", stored)
	}
}

func TestOpenCountDaysAreTheEndedDaysNotClosedYet(t *testing.T) {
	r := newCountRig(t)
	r.subscribe(t, "member-1")
	for i, sourceURL := range []string{"https://jobs.example/1", "https://jobs.example/2", "https://jobs.example/3"} {
		testkit.MustRecordThread(t, r.jobs, r.savedJob(t, sourceURL), []string{"t-1", "t-2", "t-3"}[i])
		r.clock.Advance(24 * time.Hour)
	}
	r.assertClosed(t, 1, app.NotificationCounts{Day: nextDay, Members: 1, Queued: 1})

	for before, want := range map[string][]string{
		"2026-12-04": {countedDay},
		"2026-12-05": {countedDay, "2026-12-04"},
	} {
		got, err := r.filters.OpenCountDays(t.Context(), before)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("OpenCountDays(%s) = %v, %v; want %v", before, got, err, want)
		}
	}
}

func TestSettlingKeepsTheEntryWhenItCannotBeCounted(t *testing.T) {
	r := newCountRig(t)
	r.subscribe(t, "member-1")
	fingerprint := r.savedJob(t, "https://jobs.example/1")
	testkit.MustRecordThread(t, r.jobs, fingerprint, "thread-1")

	if err := r.filters.SettlePendingDM(t.Context(), "member-1", fingerprint, "lost"); err == nil {
		t.Fatal("SettlePendingDM accepted an unknown outcome")
	}
	if err := r.filters.SettlePendingDM(t.Context(), "", fingerprint, app.DMDelivered); err == nil {
		t.Fatal("SettlePendingDM accepted an empty user id")
	}
	execSQL(t, r.db, `CREATE TRIGGER fail_count BEFORE UPDATE ON notification_day
		BEGIN SELECT RAISE(ABORT, 'count refused'); END`)
	if err := r.filters.SettlePendingDM(t.Context(), "member-1", fingerprint, app.DMDelivered); err == nil {
		t.Fatal("SettlePendingDM hid a failed count")
	}

	pending, err := r.filters.PendingDMs(t.Context())
	if err != nil || len(pending) != 1 {
		t.Fatalf("PendingDMs = %+v, %v; want the entry kept", pending, err)
	}
}

func TestTheNotificationDayTableHoldsNoUserID(t *testing.T) {
	r := newCountRig(t)
	rows := queryStrings(t, r.db, "SELECT name FROM pragma_table_info('notification_day') ORDER BY cid")
	if want := []string{"day", "queued", "delivered", "refused", "members"}; !slices.Equal(rows, want) {
		t.Fatalf("columns = %v, want only the day and its counts %v", rows, want)
	}
}

func TestNotificationCountsReportAClosedDatabase(t *testing.T) {
	r := newCountRig(t)
	if err := r.db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if days, err := r.filters.OpenCountDays(t.Context(), nextDay); err == nil || days != nil {
		t.Fatalf("OpenCountDays = %v, %v; want an error", days, err)
	}
	if got, closed, err := r.filters.CloseCountDay(t.Context(), countedDay, 1); err == nil || closed {
		t.Fatalf("CloseCountDay = %+v, %v, %v; want an error", got, closed, err)
	}
	if err := r.filters.SettlePendingDM(t.Context(), "member-1", "fp", app.DMDelivered); err == nil {
		t.Fatal("SettlePendingDM on a closed database: want an error")
	}
}

func queryInt(t *testing.T, db *sql.DB, query string) int {
	t.Helper()
	var got int
	if err := db.QueryRowContext(t.Context(), query).Scan(&got); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return got
}

func queryStrings(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close rows: %v", err)
		}
	}()
	var out []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			t.Fatalf("%s: scan: %v", query, err)
		}
		out = append(out, value)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%s: rows: %v", query, err)
	}
	return out
}
