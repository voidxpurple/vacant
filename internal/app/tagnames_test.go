package app_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func tagNamesFor(t *testing.T, messages app.Messages) app.TagNames {
	t.Helper()
	names, err := app.NewTagNames(messages)
	if err != nil {
		t.Fatalf("NewTagNames: %v", err)
	}
	return names
}

func syncTagsFor(t *testing.T, forum app.TagForum) *app.SyncTags {
	t.Helper()
	return app.NewSyncTags(forum, tagNamesFor(t, testkit.TagMessages()), testkit.TagEmoji(t))
}

func TestTagMessageKeysAreTheTwentyDistinctKeysUnderPostTag(t *testing.T) {
	keys := app.TagMessageKeys()
	if len(keys) != 20 {
		t.Fatalf("%d keys, want 20", len(keys))
	}
	seen := map[string]bool{}
	for _, key := range keys {
		if seen[key] || !strings.HasPrefix(key, "post.tag.") {
			t.Fatalf("key %q is repeated or not under post.tag.", key)
		}
		seen[key] = true
	}
	for _, want := range []string{
		"post.tag.shared.operations", "post.tag.area.data", "post.tag.area.ai",
		"post.tag.work_model.remote", "post.tag.contract.employee",
	} {
		if !seen[want] {
			t.Errorf("keys lack %q", want)
		}
	}
	for _, shared := range []string{
		"post.tag.area.devops", "post.tag.area.cloud", "post.tag.area.infra-sre", "post.tag.area.dba",
	} {
		if seen[shared] {
			t.Errorf("%q has a tag of its own, want a shared tag", shared)
		}
	}
}

func TestAreasThatShareATagPostWithItAndKeepTheirDisplayNames(t *testing.T) {
	tests := []struct {
		area domain.Area
		tag  string
	}{
		{domain.AreaDevops, "T-operations"},
		{domain.AreaCloud, "T-operations"},
		{domain.AreaInfraSRE, "T-operations"},
		{domain.AreaData, "T-data"},
		{domain.AreaDBA, "T-data"},
		{domain.AreaAI, "T-ai"},
	}
	for _, tt := range tests {
		t.Run(string(tt.area), func(t *testing.T) {
			job := jobWith(t, func(c *domain.JobCandidate) {
				c.Area, c.StackLanguages = tt.area, []domain.ProgrammingLanguage{domain.LanguageJava}
			})

			post := render(t, rendererFor(t, englishMessages()), job, domain.LanguageEvaluation{})

			if len(post.Tags) == 0 || post.Tags[0] != tt.tag || post.AreaTag != tt.tag {
				t.Fatalf("tags = %v, area tag %q, want %q first", post.Tags, post.AreaTag, tt.tag)
			}
			name := testkit.TagName(string(tt.area))
			if !strings.Contains(post.Title, name) || !strings.Contains(post.Body, name) {
				t.Fatalf("title %q and body do not show %q:\n%s", post.Title, name, post.Body)
			}
		})
	}
}

func TestRenderersRequireTheDisplayNameOfEveryArea(t *testing.T) {
	for _, area := range domain.Areas() {
		t.Run(string(area), func(t *testing.T) {
			post := englishMessages()
			delete(post, app.AreaTagKey(area))
			if r, err := app.NewPostRenderer(post); !errors.Is(err, app.ErrMissingMessage) || !reflect.ValueOf(r).IsZero() {
				t.Fatalf("NewPostRenderer = %+v, %v; want zero and ErrMissingMessage", r, err)
			}
			log := logEnglishMessages()
			delete(log, app.AreaTagKey(area))
			if r, err := app.NewLogRenderer(log); !errors.Is(err, app.ErrMissingMessage) || !reflect.ValueOf(r).IsZero() {
				t.Fatalf("NewLogRenderer = %+v, %v; want zero and ErrMissingMessage", r, err)
			}
		})
	}
}

func TestNewTagNamesRequiresEveryTagKey(t *testing.T) {
	for _, key := range app.TagMessageKeys() {
		t.Run(key, func(t *testing.T) {
			missing := testkit.TagMessages()
			delete(missing, key)
			names, err := app.NewTagNames(missing)
			if !errors.Is(err, app.ErrMissingMessage) {
				t.Fatalf("missing key: names %+v, error = %v, want ErrMissingMessage", names, err)
			}
			blank := testkit.TagMessages()
			blank[key] = "  "
			names, err = app.NewTagNames(blank)
			if !errors.Is(err, app.ErrMissingMessage) {
				t.Fatalf("blank value: names %+v, error = %v, want ErrMissingMessage", names, err)
			}
		})
	}
}

func TestTagNamesOfAJobAreTheDisplayNamesOfItsAreaWorkModelAndContract(t *testing.T) {
	messages := testkit.TagMessages()
	messages["post.tag.area.backend"] = "Back-end"
	messages["post.tag.work_model.remote"] = "Remoto"
	messages["post.tag.contract.employee"] = "Empregado"
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.Area, c.WorkModel, c.ContractType = domain.AreaBackend, domain.WorkModelRemote, domain.ContractEmployee
	})

	got := tagNamesFor(t, messages).Of(job)

	if want := []string{"Back-end", "Remoto", "Empregado"}; !slices.Equal(got, want) {
		t.Fatalf("tags = %v, want %v", got, want)
	}

	onlyArea := jobWith(t, func(c *domain.JobCandidate) {
		c.Area, c.WorkModel, c.ContractType = domain.AreaBackend, "", ""
		c.Location = domain.Location{}
	})
	if got := tagNamesFor(t, messages).Of(onlyArea); !slices.Equal(got, []string{"Back-end"}) {
		t.Fatalf("only-area tags = %v, want [Back-end]", got)
	}
}

func TestTagNamesAllAreTheTwentyDisplayNamesInCatalogOrder(t *testing.T) {
	messages := testkit.TagMessages()
	got := tagNamesFor(t, messages).All()

	var want []string
	for _, key := range app.TagMessageKeys() {
		want = append(want, messages[key])
	}
	if len(got) != 20 || !slices.Equal(got, want) {
		t.Fatalf("names = %v, want %v", got, want)
	}
}

func TestTagNamesKeepTheirOwnCopyOfTheMessages(t *testing.T) {
	messages := testkit.TagMessages()
	names := tagNamesFor(t, messages)
	messages["post.tag.area.backend"] = "Changed"

	if slices.Contains(names.All(), "Changed") {
		t.Fatal("the names follow later changes of the map")
	}
}

func TestRenderedTagsAreAmongTheNamesSyncTagsCreates(t *testing.T) {
	messages := englishMessages()
	forum := testkit.NewFakeTagForum()
	report, err := app.NewSyncTags(forum, tagNamesFor(t, messages), testkit.TagEmoji(t)).Run(t.Context())
	if err != nil || len(report.Created) != 20 {
		t.Fatalf("Run = %+v, %v; want 20 tags created", report, err)
	}
	renderer := rendererFor(t, messages)
	for _, g := range goldenJobs() {
		t.Run(g.name, func(t *testing.T) {
			job := jobWith(t, func(c *domain.JobCandidate) { g.mutate(t, c) })
			for _, tag := range render(t, renderer, job, g.evaluation).Tags {
				if !slices.Contains(forum.TagNames(), tag) {
					t.Fatalf("tag %q is not in the forum %v", tag, forum.TagNames())
				}
			}
		})
	}
}
