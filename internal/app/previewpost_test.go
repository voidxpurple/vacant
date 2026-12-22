package app_test

import (
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

func TestPreviewPostRendersTheBuiltInSampleAsTheGoldenPost(t *testing.T) {
	preview := app.NewPreviewPost(testkit.FixedRenderer(rendererFor(t, englishMessages())))

	post, err := preview.Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	testkit.AssertGolden(t, "preview_sample", snapshot(post))
}

func TestPreviewPostSampleKeepsTheLimitsOfTheTemplate(t *testing.T) {
	post, err := app.NewPreviewPost(testkit.FixedRenderer(rendererFor(t, englishMessages()))).Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if units(post.Title) > maxTitleUnits || units(post.Body) > maxBodyUnits {
		t.Fatalf("title has %d units and body %d, want at most %d and %d",
			units(post.Title), units(post.Body), maxTitleUnits, maxBodyUnits)
	}
	if want := []string{"T-backend", "T-remote", "T-employee"}; !slices.Equal(post.Tags, want) {
		t.Fatalf("tags = %v, want %v", post.Tags, want)
	}
}

func TestPreviewPostIsTheSameEveryTime(t *testing.T) {
	preview := app.NewPreviewPost(testkit.FixedRenderer(rendererFor(t, englishMessages())))

	first, err := preview.Run(t.Context())
	if err != nil {
		t.Fatalf("first Run: %v", err)
	}
	second, err := preview.Run(t.Context())
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if first.Title != second.Title || first.Body != second.Body || !slices.Equal(first.Tags, second.Tags) {
		t.Fatalf("two previews differ:\n%+v\n%+v", first, second)
	}
}
