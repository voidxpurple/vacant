package discord_test

import (
	"testing"

	adapter "vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

func TestNotifySetStoresIncludeMissingData(t *testing.T) {
	commands, recorder, store, sender := newNotifyCommandsHarness(t, app.LocaleEnglish)

	if err := commands.Handle(t.Context(), adapter.Call{
		InteractionID: interactionID,
		Token:         interactionTok,
		Root:          "notify",
		Subcommand:    "set",
		GuildID:       "1",
		UserID:        "42",
		Options:       map[string]string{"include_missing_data": "false"},
	}); err != nil {
		t.Fatalf("Handle set: %v", err)
	}
	if sender == nil || len(recorder.edited()) != 1 {
		t.Fatalf("edits = %v, want one reply", recorder.edited())
	}

	got, found, err := store.ReadFilter(t.Context(), "42")
	if err != nil || !found || got.IncludeMissingData || !got.IncludeNoStack {
		t.Fatalf("ReadFilter = (%+v, %v, %v), want only include_missing_data off", got, found, err)
	}
}

func TestSearchCommandPassesIncludeMissingDataToTheQuery(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options map[string]string
		exclude bool
	}{
		{"omitted", nil, false},
		{"on", map[string]string{"include_missing_data": "true"}, false},
		{"off", map[string]string{"include_missing_data": "false"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newSearchHarness(t, app.LocaleEnglish)
			job := testkit.SparseJob(t, "lever", "Backend", "https://jobs.example/sparse")
			if err := h.repo.SaveJob(t.Context(), job); err != nil {
				t.Fatalf("SaveJob: %v", err)
			}
			queued, err := h.repo.RecordListed(t.Context(), job.Fingerprint())
			if err != nil || queued != 0 {
				t.Fatalf("RecordListed = (%d, %v)", queued, err)
			}

			if err := h.commands.Handle(t.Context(), adapter.Call{
				InteractionID: interactionID,
				Token:         interactionTok,
				Root:          "jobs",
				Subcommand:    "search",
				GuildID:       "1",
				UserID:        "42",
				Options:       tc.options,
			}); err != nil {
				t.Fatalf("Handle search: %v", err)
			}

			if len(h.spy.queries) != 1 || h.spy.queries[0].ExcludeMissingData != tc.exclude {
				t.Fatalf("queries = %+v, want ExcludeMissingData=%v", h.spy.queries, tc.exclude)
			}
		})
	}
}
