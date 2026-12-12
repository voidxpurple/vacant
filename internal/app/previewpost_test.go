package app_test

import (
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

func TestPreviewPostRendersTheBuiltInSampleAsTheGoldenPost(t *testing.T) {
	preview := app.NewPreviewPost(rendererFor(t, englishMessages()))

	post, err := preview.Run()
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	testkit.AssertGolden(t, "preview_sample", snapshot(post))
}

func TestPreviewPostSampleKeepsTheLimitsOfTheTemplate(t *testing.T) {
	post, err := app.NewPreviewPost(rendererFor(t, englishMessages())).Run()
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if units(post.Title) > maxTitleUnits || units(post.Body) > maxBodyUnits {
		t.Fatalf("title has %d units and body %d, want at most %d and %d",
			units(post.Title), units(post.Body), maxTitleUnits, maxBodyUnits)
	}
	if !slices.Equal(post.Tags, []string{"backend", "remote", "CLT"}) {
		t.Fatalf("tags = %v, want backend, remote, CLT", post.Tags)
	}
}

func TestPreviewPostIsTheSameEveryTime(t *testing.T) {
	preview := app.NewPreviewPost(rendererFor(t, englishMessages()))

	first, err := preview.Run()
	if err != nil {
		t.Fatalf("first Run: %v", err)
	}
	second, err := preview.Run()
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if first.Title != second.Title || first.Body != second.Body || !slices.Equal(first.Tags, second.Tags) {
		t.Fatalf("two previews differ:\n%+v\n%+v", first, second)
	}
}
