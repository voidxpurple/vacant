package app_test

import (
	"errors"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

var errSetupRead = errors.New("setup read failed")

func recordedRenderer(t *testing.T, setup app.SetupReader, bundles map[string]app.Messages) app.RendererSource {
	t.Helper()
	source, err := app.RecordedPostRenderer(setup, bundles)
	if err != nil {
		t.Fatalf("RecordedPostRenderer: %v", err)
	}
	return source
}

func TestTheRecordedRendererUsesEnglishBeforeAnySetup(t *testing.T) {
	bundles := map[string]app.Messages{app.LocaleEnglish: englishMessages()}

	renderer, err := recordedRenderer(t, testkit.NewFakeSetupRecords(), bundles)(t.Context())
	if err != nil {
		t.Fatalf("renderer: %v", err)
	}

	post, err := app.NewPreviewPost(testkit.FixedRenderer(renderer)).Run(t.Context())
	if err != nil || len(post.Tags) == 0 {
		t.Fatalf("post = %+v, err = %v, want a rendered post", post, err)
	}
}

func TestTheRecordedRendererRefusesAnIncompleteBundleAtOnce(t *testing.T) {
	bundles := map[string]app.Messages{app.LocaleEnglish: {}}

	source, err := app.RecordedPostRenderer(testkit.NewFakeSetupRecords(), bundles)

	if !errors.Is(err, app.ErrMissingMessage) || source != nil {
		t.Fatalf("err = %v, want ErrMissingMessage and no source", err)
	}
}

func TestTheRecordedRendererReportsWhatStopsIt(t *testing.T) {
	failing := testkit.NewFakeSetupRecords()
	failing.FailWith(errSetupRead)
	portuguese := testkit.NewFakeSetupRecords()
	record, err := app.NewSetupRecord("1", "2", app.LocalePortuguese)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := portuguese.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	cases := map[string]struct {
		setup app.SetupReader
		want  error
	}{
		"failed read":           {setup: failing, want: errSetupRead},
		"locale with no bundle": {setup: portuguese, want: app.ErrMissingMessage},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			renderer, err := recordedRenderer(t, c.setup, nil)(t.Context())

			if !errors.Is(err, c.want) {
				t.Fatalf("renderer = %+v, err = %v, want %v", renderer, err, c.want)
			}
		})
	}
}
