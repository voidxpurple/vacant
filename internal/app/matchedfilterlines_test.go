package app_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

func deliveredText(t *testing.T, locale string, dm app.PendingDM) string {
	t.Helper()
	h := newDMHarness(t)
	record, err := app.NewSetupRecord("900", "1000", locale)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := h.setup.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	dm.UserID, dm.Fingerprint, dm.CreatedAt = "member-1", "fp-1", h.clock.Now()
	h.queue.entries = []app.PendingDM{dm}
	if err := h.useCase.DeliverPending(t.Context()); err != nil {
		t.Fatalf("DeliverPending: %v", err)
	}
	sent := h.sender.messages()
	if len(sent) != 1 {
		t.Fatalf("sent = %+v, want 1 DM", sent)
	}
	return sent[0].message
}

func TestDeliverDMsShowsOneLineForEachMatchedFilter(t *testing.T) {
	link := app.ForumPostLink("900", "4242")
	tagNames := testkit.TagMessages()
	tests := []struct {
		name   string
		locale string
		dm     app.PendingDM
		want   string
	}{
		{
			"all six filters", app.LocaleEnglish,
			app.PendingDM{Title: "Go Engineer", ThreadID: "4242", Matched: []app.MatchedFilter{
				{Filter: app.NotifyStacks, Value: "C#"},
				{Filter: app.NotifyStacks, Value: "SQL"},
				{Filter: app.NotifyAreas, Value: "backend"},
				{Filter: app.NotifyLevels, Value: "senior"},
				{Filter: app.NotifyWorkModels, Value: "remote"},
				{Filter: app.NotifyContractTypes, Value: "employee"},
				{Filter: app.NotifyLocations, Value: "brazil"},
			}},
			"New job matching your filters: **Go Engineer**\n" +
				"Stack: C#, SQL\n" +
				"Area: " + tagNames["post.tag.area.backend"] + "\n" +
				"Level: L-senior\n" +
				"Work model: " + tagNames["post.tag.work_model.remote"] + "\n" +
				"Contract: " + tagNames["post.tag.contract.employee"] + "\n" +
				"Location: Brazil\n" + link,
		},
		{
			"the locale of the server and a match with no value", app.LocalePortuguese,
			app.PendingDM{Title: "Go Engineer", ThreadID: "4242", Matched: []app.MatchedFilter{
				{Filter: app.NotifyStacks},
				{Filter: app.NotifyLevels, Value: "senior"},
			}},
			"Nova vaga para os seus filtros: **Go Engineer**\n" +
				"Stack: Sem dado\nSenioridade: PT-senior\n" + link,
		},
		{
			"an entry queued before the matched filters were recorded", app.LocaleEnglish,
			app.PendingDM{Title: "Go Engineer", ThreadID: "4242"},
			"New job matching your filters: **Go Engineer**\n" + link,
		},
		{
			"a listed job", app.LocaleEnglish,
			app.PendingDM{
				Title: "Go Engineer", Listed: true, SourceName: "lever", SourceURL: "https://jobs.example/1",
				Matched: []app.MatchedFilter{{Filter: app.NotifyLocations}},
			},
			"New job matching your filters: **Go Engineer**\n" +
				"Location: Not informed\n[lever](https://jobs.example/1)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := deliveredText(t, tt.locale, tt.dm); got != tt.want {
				t.Fatalf("DM = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewDeliverDMsNeedsEveryTextOfTheMatchedFilters(t *testing.T) {
	build := func(bundles map[string]app.Messages) error {
		useCase, err := app.NewDeliverDMs(
			&fakePendingDMStore{}, testkit.NewFakeSetupRecords(), bundles, newFakeDMSender(),
			testkit.NewFakeClock(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)), (&dmWaitRecorder{}).wait, nil)
		if err == nil {
			return nil
		}
		if useCase != nil {
			t.Fatalf("NewDeliverDMs = %v with the error %v, want no use case", useCase, err)
		}
		return fmt.Errorf("new deliver DMs: %w", err)
	}
	for _, key := range app.DMMessageKeys() {
		bundles := dmBundles()
		delete(bundles[app.LocalePortuguese], key)
		if err := build(bundles); !errors.Is(err, app.ErrMissingMessage) {
			t.Errorf("without %s: err = %v, want ErrMissingMessage", key, err)
		}
	}
	bundles := dmBundles()
	bundles[app.LocaleEnglish][app.MessageDMJobAlert] = "{title}\n{link}"
	if err := build(bundles); err == nil {
		t.Error("an alert without {filters} was accepted")
	}
}
