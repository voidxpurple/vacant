package app_test

import (
	"errors"
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func catalogTags() []string {
	tags := make([]string, 0, 19)
	for _, area := range domain.Areas() {
		tags = append(tags, string(area))
	}
	for _, workModel := range domain.WorkModels() {
		tags = append(tags, string(workModel))
	}
	for _, contract := range domain.ContractTypes() {
		tags = append(tags, string(contract))
	}
	return tags
}

func sorted(names []string) []string {
	out := slices.Clone(names)
	slices.Sort(out)
	return out
}

func TestWantedTagsAreTheNineteenOfR008(t *testing.T) {
	wanted := app.WantedTags()

	if len(wanted) != 19 {
		t.Fatalf("wanted %d tags, want 19", len(wanted))
	}
	if !slices.Equal(sorted(wanted), sorted(catalogTags())) {
		t.Fatalf("wanted tags = %v, want the area, work model and contract catalogs", wanted)
	}
}

func TestSyncTagsFillsAnEmptyForumWithNineteenTagsAndIsIdempotent(t *testing.T) {
	forum := testkit.NewFakeTagForum()
	useCase := app.NewSyncTags(forum)

	first, err := useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("first Run: %v", err)
	}
	second, err := useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if got := forum.TagNames(); len(got) != 19 {
		t.Fatalf("forum has %d tags, want 19: %v", len(got), got)
	}
	if !slices.Equal(sorted(forum.TagNames()), sorted(catalogTags())) {
		t.Fatalf("forum tags = %v, want the catalogs", forum.TagNames())
	}
	if len(first.Created) != 19 {
		t.Fatalf("first run created %d tags, want 19", len(first.Created))
	}
	if len(second.Created) != 0 {
		t.Fatalf("second run created %v, want none", second.Created)
	}
	if forum.AddCalls() != 1 {
		t.Fatalf("AddTags called %d times, want 1", forum.AddCalls())
	}
}

func TestSyncTagsCreatesOnlyTheMissingTags(t *testing.T) {
	forum := testkit.NewFakeTagForum("backend", "remote", "CLT")

	report, err := app.NewSyncTags(forum).Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(report.Created) != 16 {
		t.Fatalf("created %d tags, want 16: %v", len(report.Created), report.Created)
	}
	for _, kept := range []string{"backend", "remote", "CLT"} {
		if slices.Contains(report.Created, kept) {
			t.Fatalf("created %q again", kept)
		}
	}
	if len(forum.TagNames()) != 19 {
		t.Fatalf("forum has %d tags, want 19", len(forum.TagNames()))
	}
}

func TestSyncTagsKeepsAndReportsAnExtraTag(t *testing.T) {
	forum := testkit.NewFakeTagForum("legacy", "backend")

	report, err := app.NewSyncTags(forum).Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !slices.Equal(report.Extra, []string{"legacy"}) {
		t.Fatalf("extra = %v, want [legacy]", report.Extra)
	}
	if !slices.Contains(forum.TagNames(), "legacy") {
		t.Fatalf("forum tags = %v, want legacy kept", forum.TagNames())
	}
	if len(forum.TagNames()) != 20 {
		t.Fatalf("forum has %d tags, want 20 (19 plus the extra)", len(forum.TagNames()))
	}
}

func TestSyncTagsFailsBeforeChangingAnythingWhenTheForumCannotHoldTheTags(t *testing.T) {
	forum := testkit.NewFakeTagForum("legacy-1", "legacy-2", "backend")

	report, err := app.NewSyncTags(forum).Run(t.Context())

	var tooMany *app.TooManyTagsError
	if !errors.As(err, &tooMany) || len(report.Created) != 0 {
		t.Fatalf("error = %v, want a TooManyTagsError", err)
	}
	if !errors.Is(err, app.ErrTooManyTags) {
		t.Fatalf("error = %v, want ErrTooManyTags", err)
	}
	if tooMany.Needed != 21 || tooMany.Limit != 20 {
		t.Fatalf("needed %d of %d, want 21 of 20", tooMany.Needed, tooMany.Limit)
	}
	if !slices.Equal(tooMany.Extra, []string{"legacy-1", "legacy-2"}) {
		t.Fatalf("extra = %v, want both legacy tags by name", tooMany.Extra)
	}
	if forum.AddCalls() != 0 {
		t.Fatalf("AddTags called %d times, want 0", forum.AddCalls())
	}
	if len(forum.TagNames()) != 3 {
		t.Fatalf("forum has %d tags, want the 3 it started with", len(forum.TagNames()))
	}
}

func TestSyncTagsReportsAForumThatCannotBeRead(t *testing.T) {
	forum := testkit.NewFakeTagForum()
	boom := errors.New("boom")
	forum.FailReadWith(boom)

	report, err := app.NewSyncTags(forum).Run(t.Context())

	if !errors.Is(err, boom) || len(report.Created) != 0 {
		t.Fatalf("error = %v, want the read failure", err)
	}
}

func TestSyncTagsReportsATagThatCannotBeAdded(t *testing.T) {
	forum := testkit.NewFakeTagForum()
	boom := errors.New("boom")
	forum.FailAddWith(boom)

	report, err := app.NewSyncTags(forum).Run(t.Context())

	if !errors.Is(err, boom) || len(report.Created) != 0 {
		t.Fatalf("error = %v, want the add failure", err)
	}
}
