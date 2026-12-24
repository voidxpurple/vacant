package app_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

type fakeResultLog struct {
	batches []app.ResultBatch
	err     error
}

func (f *fakeResultLog) WriteBatch(_ context.Context, batch app.ResultBatch) error {
	if f.err != nil {
		return f.err
	}
	batch.Entries = slices.Clone(batch.Entries)
	f.batches = append(f.batches, batch)
	return nil
}

type logCollectHarness struct {
	repository    *testkit.FakeRepository
	memberFilters *testkit.FakeMemberFilterStore
	publisher     *testkit.FakePublisher
	setup         *testkit.FakeSetupRecords
	resultLog     *fakeResultLog
	clock         *testkit.FakeClock
	logs          *bytes.Buffer
	publish       *app.PublishJob
	useCase       *app.CollectJobs
}

func newLogCollectHarness(
	t *testing.T,
	candidates map[string]app.Candidate,
	logForumID string,
	locale string,
	sources ...app.JobSource,
) logCollectHarness {
	t.Helper()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC))
	memberFilters := testkit.NewFakeMemberFilterStore()
	repository := testkit.NewFakeRepositoryWithClock(clock)
	repository.WithMemberFilters(memberFilters)
	publisher := testkit.NewFakePublisher()
	setup := testkit.NewFakeSetupRecords()
	record, err := app.NewSetupRecord("1", "100", locale)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	record.LogForumID = logForumID
	if err := setup.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	resultLog := &fakeResultLog{}
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	publish := app.NewPublishJob(testkit.FixedRenderer(rendererFor(t, englishMessages())), repository, publisher, logger)
	bundles := map[string]app.Messages{
		app.LocaleEnglish:    logEnglishMessages(),
		app.LocalePortuguese: logPortugueseMessages(),
	}
	useCase := app.NewCollectJobs(
		sources, extractorFrom(candidates), newPolicy(t), repository,
		publish, nil, clock, logger,
		app.WithResultLog(resultLog, setup, bundles),
	)
	return logCollectHarness{
		repository:    repository,
		memberFilters: memberFilters,
		publisher:     publisher,
		setup:         setup,
		resultLog:     resultLog,
		clock:         clock,
		logs:          logs,
		publish:       publish,
		useCase:       useCase,
	}
}

func (h logCollectHarness) entries() []string {
	var out []string
	for _, batch := range h.resultLog.batches {
		out = append(out, batch.Entries...)
	}
	return out
}

func TestCollectJobsHandsEachSourceItsOwnBatchWithItsNameAndIntro(t *testing.T) {
	firstURL := "https://jobs.example/first"
	secondURL := "https://jobs.example/second"
	h := newLogCollectHarness(t, map[string]app.Candidate{
		firstURL:  candidateFor(t, firstURL, domain.LanguageGo),
		secondURL: candidateFor(t, secondURL, domain.LanguageGo),
	}, "9900", app.LocalePortuguese,
		testkit.NewFakeSource("github:backend-br/vagas", []app.RawJob{rawAt(firstURL)}, nil),
		testkit.NewFakeSource("lever", []app.RawJob{rawAt(secondURL)}, nil),
	)

	if report, err := h.useCase.Run(t.Context()); err != nil || len(report.Sources) != 2 {
		t.Fatalf("Run = %+v, %v", report, err)
	}

	if len(h.resultLog.batches) != 2 {
		t.Fatalf("batches = %+v, want one for each source", h.resultLog.batches)
	}
	for i, want := range []struct{ source, url string }{
		{"github:backend-br/vagas", firstURL},
		{"lever", secondURL},
	} {
		batch := h.resultLog.batches[i]
		if batch.Source != want.source || batch.Title != want.source || batch.Intro != "Resultados de "+want.source {
			t.Fatalf("batch %d = %q with intro %q, want source %q", i, batch.Source, batch.Intro, want.source)
		}
		if len(batch.Entries) != 1 || !strings.Contains(batch.Entries[0], want.url) {
			t.Fatalf("batch %d entries = %v, want the job of %s", i, batch.Entries, want.url)
		}
	}
}

func TestCollectJobsLogsPublishedAndNewlyRejectedJobs(t *testing.T) {
	pubURL := "https://jobs.example/pub"
	warnURL := "https://jobs.example/warn"
	rejURL := "https://jobs.example/rej"

	pub := candidateFor(t, pubURL, domain.LanguageGo)
	pub.ApplyLink = "https://apply.example/pub"
	warn := candidateFor(t, warnURL, domain.LanguageJava, domain.LanguagePHP)
	rej := candidateFor(t, rejURL, domain.LanguageGo)
	rej.Area = ""

	source := testkit.NewFakeSource("fake", []app.RawJob{rawAt(pubURL), rawAt(warnURL), rawAt(rejURL)}, nil)
	h := newLogCollectHarness(t, map[string]app.Candidate{
		pubURL:  pub,
		warnURL: warn,
		rejURL:  rej,
	}, "9900", app.LocaleEnglish, source)
	if err := h.memberFilters.ReplaceAreas(t.Context(), "member-1", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas member-1: %v", err)
	}
	if err := h.memberFilters.ReplaceAreas(t.Context(), "member-2", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas member-2: %v", err)
	}

	report, err := h.useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Sources[0].Published != 2 || report.Sources[0].Rejected != 1 {
		t.Fatalf("report = %+v, want 2 published and 1 rejected", report.Sources[0])
	}

	if len(h.resultLog.batches) != 1 || len(h.resultLog.batches[0].Entries) != 3 {
		t.Fatalf("batches = %+v, want 1 batch with 3 messages (one per job)", h.resultLog.batches)
	}
	entries := h.entries()
	if !strings.Contains(entries[0], "Job link: "+rejURL) ||
		!strings.Contains(entries[0], "Result: Rejected") ||
		!strings.Contains(entries[0], "Reason: Sentence for area-missing (area-missing)") ||
		!strings.Contains(entries[0], "Area: Unknown") ||
		strings.Contains(entries[0], "Notifications queued:") {
		t.Fatalf("unexpected rejected entry:\n%s", entries[0])
	}
	if !strings.Contains(entries[1], "Job link: "+pubURL) ||
		!strings.Contains(entries[1], "Apply link: https://apply.example/pub") ||
		!strings.Contains(entries[1], "Result: Published") ||
		!strings.Contains(entries[1], "Reason: Passed the community policy (accepted)") ||
		!strings.Contains(entries[1], "Notifications queued: 2") ||
		strings.Contains(entries[1], "member-1") ||
		strings.Contains(entries[1], "member-2") {
		t.Fatalf("unexpected published entry:\n%s", entries[1])
	}
	if !strings.Contains(entries[2], "Job link: "+warnURL) ||
		!strings.Contains(entries[2], "Result: Published") ||
		!strings.Contains(entries[2], "Reason: Names a language outside the community policy (language-warning)") ||
		!strings.Contains(entries[2], "Notifications queued: 2") {
		t.Fatalf("unexpected warned entry:\n%s", entries[2])
	}
}

func TestCollectJobsDoesNotLogRepeatedRejectionForSameReasonAndLogsNewReason(t *testing.T) {
	rejURL := "https://jobs.example/rej"
	missingArea := candidateFor(t, rejURL, domain.LanguageGo)
	missingArea.Area = ""
	bannedLang := candidateFor(t, rejURL, domain.LanguagePHP)

	candidates := map[string]app.Candidate{rejURL: missingArea}
	source := testkit.NewFakeSource("fake", []app.RawJob{rawAt(rejURL)}, nil)
	h := newLogCollectHarness(t, candidates, "9900", app.LocaleEnglish, source)

	if report, err := h.useCase.Run(t.Context()); err != nil || len(report.Sources) != 1 {
		t.Fatalf("first Run: %+v, %v", report, err)
	}
	if got := len(h.entries()); got != 1 {
		t.Fatalf("first run entries = %d, want 1", got)
	}

	if report, err := h.useCase.Run(t.Context()); err != nil || report.Sources[0].Rejected != 1 {
		t.Fatalf("second Run: %+v, %v", report, err)
	}
	if got := len(h.resultLog.batches); got != 1 {
		t.Fatalf("second run sent %d total batches, want still 1 (no new entry)", got)
	}

	candidates[rejURL] = bannedLang
	if report, err := h.useCase.Run(t.Context()); err != nil || report.Sources[0].Rejected != 1 {
		t.Fatalf("third Run: %+v, %v", report, err)
	}
	entries := h.entries()
	if len(entries) != 2 || !strings.Contains(entries[1], "(language-banned)") {
		t.Fatalf("third run entries = %+v, want second entry with language-banned", entries)
	}
}

func TestCollectJobsSendsOneMessagePerEntryAndContinuesOnWriteFailure(t *testing.T) {
	candidates := map[string]app.Candidate{}
	var raws []app.RawJob
	for i := range 10 {
		u := "https://jobs.example/" + strings.Repeat("x", 100) + string(rune('a'+i))
		c := candidateFor(t, u, domain.LanguageGo)
		c.ApplyLink = "https://apply.example/" + strings.Repeat("y", 150)
		c.Company = strings.Repeat("Z", 80)
		candidates[u] = c
		raws = append(raws, rawAt(u))
	}
	source := testkit.NewFakeSource("fake", raws, nil)
	h := newLogCollectHarness(t, candidates, "9900", app.LocaleEnglish, source)

	report, err := h.useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Sources[0].Published != 10 {
		t.Fatalf("published = %d, want 10", report.Sources[0].Published)
	}
	if len(h.resultLog.batches) != 1 || len(h.resultLog.batches[0].Entries) != 10 {
		t.Fatalf("batches = %+v, want 1 batch with 10 individual messages", h.resultLog.batches)
	}
	for _, msg := range h.resultLog.batches[0].Entries {
		if n := len(utf16.Encode([]rune(msg))); n > 2000 {
			t.Fatalf("message exceeds 2000 UTF-16 units: %d", n)
		}
	}

	h.resultLog.err = errors.New("log failed")
	u2 := "https://jobs.example/next"
	candidates[u2] = candidateFor(t, u2, domain.LanguageGo)
	source.SetJobs([]app.RawJob{rawAt(u2)})
	report2, err := h.useCase.Run(t.Context())
	if err != nil || report2.Sources[0].Published != 1 {
		t.Fatalf("run after write failure = %+v, %v; want Published=1 and nil error", report2, err)
	}
}

func TestCollectJobsLogsPostCreatedWhenRecordThreadFailsAndSkipsRetryRun(t *testing.T) {
	url := "https://jobs.example/unrecorded"
	source := testkit.NewFakeSource("fake", []app.RawJob{rawAt(url)}, nil)
	h := newLogCollectHarness(t, map[string]app.Candidate{
		url: candidateFor(t, url, domain.LanguageGo),
	}, "9900", app.LocaleEnglish, source)
	h.repository.FailRecordThreadWith(errBoom)

	first, err := h.useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("first Run: %v", err)
	}
	if first.Sources[0].PublishFailed != 1 {
		t.Fatalf("first PublishFailed = %d, want 1", first.Sources[0].PublishFailed)
	}
	if got := len(h.entries()); got != 1 ||
		!strings.Contains(h.entries()[0], "Result: Published") ||
		!strings.Contains(h.entries()[0], "Notifications queued: Unknown") {
		t.Fatalf("first run entries = %+v, want 1 published entry with unknown queued count", h.entries())
	}

	h.repository.FailRecordThreadWith(nil)
	second, err := h.useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if second.Sources[0].Published != 1 {
		t.Fatalf("second Published = %d, want 1 (thread recorded)", second.Sources[0].Published)
	}
	if got := len(h.entries()); got != 1 {
		t.Fatalf("entries after retry = %d, want still 1 (no new entry)", got)
	}
}

func TestCollectJobsLogsUnknownCountWhenDMsAreNotQueued(t *testing.T) {
	url := "https://jobs.example/unqueued"
	source := testkit.NewFakeSource("fake", []app.RawJob{rawAt(url)}, nil)
	h := newLogCollectHarness(t, map[string]app.Candidate{
		url: candidateFor(t, url, domain.LanguageGo),
	}, "9900", app.LocaleEnglish, source)
	h.repository.FailRecordThreadWith(app.ErrDMsNotQueued)

	report, err := h.useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Sources[0].Published != 1 {
		t.Fatalf("Published = %d, want 1", report.Sources[0].Published)
	}
	entries := h.entries()
	if len(entries) != 1 || !strings.Contains(entries[0], "Notifications queued: Unknown") {
		t.Fatalf("entries = %+v, want 1 published entry with unknown queued count", entries)
	}
}

func TestCollectJobsDiscardsEntriesWithoutLogForumAndSkipsNonLogOutcomes(t *testing.T) {
	u1 := "https://jobs.example/1"
	u2 := "https://jobs.example/2"
	source := testkit.NewFakeSource("fake", []app.RawJob{rawAt(u1), rawAt(u2)}, nil)
	h := newLogCollectHarness(t, map[string]app.Candidate{
		u1: candidateFor(t, u1, domain.LanguageGo),
		u2: candidateFor(t, u2, domain.LanguagePHP),
	}, "", app.LocaleEnglish, source)

	report, err := h.useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Sources[0].Published != 1 || report.Sources[0].Rejected != 1 {
		t.Fatalf("report = %+v, want Published=1 Rejected=1", report.Sources[0])
	}
	if len(h.resultLog.batches) != 0 {
		t.Fatalf("batches = %+v, want none when no log forum is recorded", h.resultLog.batches)
	}

	record, found, err := h.setup.ReadSetup(t.Context())
	if err != nil || !found {
		t.Fatalf("ReadSetup = %+v, %v, %v", record, found, err)
	}
	record.LogForumID = "9900"
	if err := h.setup.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}

	if second, err := h.useCase.Run(t.Context()); err != nil || second.Sources[0].Duplicates != 1 {
		t.Fatalf("second Run = %+v, %v", second, err)
	}
	if len(h.resultLog.batches) != 0 {
		t.Fatalf("batches = %+v, want none for duplicate + repeated rejection", h.resultLog.batches)
	}
}

func TestCollectJobsLogsPendingTooOldOnceAndSkipsOverCapAndFailedPublish(t *testing.T) {
	oldURL := "https://jobs.example/pending-old"
	oldJob, err := domain.NewJob(candidateFor(t, oldURL, domain.LanguageGo).JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}

	candidates := map[string]app.Candidate{}
	var raws []app.RawJob
	for i := range 16 {
		u := "https://jobs.example/cap-" + string(rune('a'+i))
		c := candidateFor(t, u, domain.LanguageGo)
		c.PublishedAt = time.Date(2026, 12, 18, 12, i, 0, 0, time.UTC)
		candidates[u] = c
		raws = append(raws, rawAt(u))
	}
	failURL := "https://jobs.example/fail-pub"
	failCandidate := candidateFor(t, failURL, domain.LanguageGo)
	failCandidate.PublishedAt = time.Date(2026, 12, 19, 11, 0, 0, 0, time.UTC)
	candidates[failURL] = failCandidate

	source := testkit.NewFakeSource("fake", raws, nil)
	h := newLogCollectHarness(t, candidates, "9900", app.LocaleEnglish, source)
	if err := h.repository.SavePending(t.Context(), oldJob, nil); err != nil {
		t.Fatalf("SavePending: %v", err)
	}
	h.clock.Advance(40 * 24 * time.Hour)
	for u, c := range candidates {
		c.PublishedAt = h.clock.Now().Add(-time.Hour)
		candidates[u] = c
	}

	if first, err := h.useCase.Run(t.Context()); err != nil || first.Sources[0].Published != 15 {
		t.Fatalf("first Run = %+v, %v; want Published=15", first, err)
	}
	entries := h.entries()
	if len(entries) != 16 {
		t.Fatalf("entries = %d, want 16 (1 pending too-old + 15 published, 16th over cap skipped)", len(entries))
	}
	if !strings.Contains(entries[0], "Job link: "+oldURL) || !strings.Contains(entries[0], "(too-old)") {
		t.Fatalf("first entry = %s, want pending too-old", entries[0])
	}

	source.SetJobs([]app.RawJob{rawAt(failURL)})
	h.publisher.FailWith(errBoom)
	if second, err := h.useCase.Run(t.Context()); err != nil || second.Sources[0].PublishFailed != 2 {
		t.Fatalf("failed publish Run = %+v, %v", second, err)
	}
	if got := len(h.entries()); got != 16 {
		t.Fatalf("entries after failed publish = %d, want still 16", got)
	}
}

func TestCollectJobsLogsPendingRejectedByLanguagePolicy(t *testing.T) {
	url := "https://jobs.example/pending-php-sql"
	candidate := candidateFor(t, url, domain.LanguagePHP, domain.LanguageSQL)
	candidate.SourceName = "fake"
	job, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}

	source := testkit.NewFakeSource("fake", nil, nil)
	h := newLogCollectHarness(t, nil, "9900", app.LocaleEnglish, source)
	if err := h.repository.SavePending(t.Context(), job, nil); err != nil {
		t.Fatalf("SavePending: %v", err)
	}

	report, err := h.useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Sources[0].Published != 0 || report.Sources[0].Rejected != 1 {
		t.Fatalf("report = %+v, want 0 published and 1 rejected", report.Sources[0])
	}
	entries := h.entries()
	if len(entries) != 1 ||
		!strings.Contains(entries[0], "Job link: "+url) ||
		!strings.Contains(entries[0], "(language-banned)") {
		t.Fatalf("entries = %+v, want one language-banned entry for %s", entries, url)
	}
}

func TestCollectJobsUsesPortugueseBundleWhenSetupLocaleIsPortuguese(t *testing.T) {
	url := "https://jobs.example/pt"
	source := testkit.NewFakeSource("fake", []app.RawJob{rawAt(url)}, nil)
	h := newLogCollectHarness(t, map[string]app.Candidate{
		url: candidateFor(t, url, domain.LanguageGo),
	}, "9900", app.LocalePortuguese, source)

	report, err := h.useCase.Run(t.Context())
	if err != nil || report.Sources[0].Published != 1 {
		t.Fatalf("Run = %+v, %v", report, err)
	}
	entries := h.entries()
	if len(entries) != 1 ||
		!strings.Contains(entries[0], "Resultado: Publicada") ||
		!strings.Contains(entries[0], "Motivo: Aprovada pela pol\u00edtica da comunidade (accepted)") {
		t.Fatalf("entries = %+v, want Portuguese labels with stable reason", entries)
	}
}
