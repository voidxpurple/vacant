package main

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"vacant/internal/adapters/scheduler"
	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/app"
	"vacant/internal/domain"
)

type postRecorder struct {
	posts []app.Post
}

func (p *postRecorder) Publish(_ context.Context, post app.Post) (string, error) {
	p.posts = append(p.posts, post)
	return "1", nil
}

func TestAChangeOfLocaleReachesTheNextPublishWithoutARestart(t *testing.T) {
	setup := recorded
	candidate := sampleGoneCandidate(t, "fake")
	source := &fakeSource{name: "fake", fetch: func() ([]app.RawJob, error) {
		setup.record.Locale = app.LocalePortuguese
		return []app.RawJob{{
			SourceName:  "fake",
			SourceURL:   candidate.SourceURL,
			Title:       candidate.Title,
			Company:     candidate.Company,
			PublishedAt: candidate.PublishedAt,
		}}, nil
	}}
	entry := entryOf(source, true)
	open := entry.Open
	entry.Open = func(client *etiquette.Client) (sourceKit, error) {
		kit, err := open(client)
		kit.Extract = func(app.RawJob) (app.Candidate, error) { return candidate, nil }
		return kit, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clock := &fixedClock{now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	slept := 0
	sleep := func(_ context.Context, d time.Duration) error {
		clock.advance(d)
		slept++
		if slept > 1 {
			cancel()
		}
		return nil
	}
	publisher := &postRecorder{}

	err := startCollection(ctx, collectionDeps{
		Setup:      &setup,
		Bundles:    messagesFor(t),
		Repository: noRepository{},
		Publisher:  publisher,
		Entries:    []sourceEntry{entry},
		Clock:      clock,
		Sleep:      scheduler.Sleep(sleep),
		Random:     func() float64 { return 0 },
		LastRuns:   memoryRuns{},
		Log:        slog.New(slog.DiscardHandler),
	})

	if err != nil || len(publisher.posts) == 0 {
		t.Fatalf("err = %v, posts = %d; want at least one post", err, len(publisher.posts))
	}
	job, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	renderer, err := app.NewPostRenderer(messagesFor(t)[app.LocalePortuguese])
	if err != nil {
		t.Fatalf("NewPostRenderer: %v", err)
	}
	want, err := renderer.Render(job, domain.LanguageEvaluation{})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	got := publisher.posts[0]
	if got.Title != want.Title || !slices.Equal(got.Tags, want.Tags) {
		t.Fatalf("post = %q %v, want %q %v", got.Title, got.Tags, want.Title, want.Tags)
	}
}
