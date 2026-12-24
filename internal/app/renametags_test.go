package app_test

import (
	"errors"
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

func portugueseContractTagNames(t *testing.T) app.TagNames {
	t.Helper()
	messages := testkit.TagMessages()
	messages["post.tag.contract.employee"] = "CLT/Efetivo"
	messages["post.tag.contract.contractor"] = "PJ/Freelancer"
	messages["post.tag.contract.internship"] = "Est\u00e1gio"
	names, err := app.NewTagNames(messages)
	if err != nil {
		t.Fatalf("NewTagNames: %v", err)
	}
	return names
}

func TestRenameContractTagsRenamesOldPortugueseNamesInPlaceAndKeepsEmojiAndExtraTags(t *testing.T) {
	forum := testkit.NewFakeTagForumWith(
		app.ForumTag{Name: "Empregado", Emoji: "e1", HasEmoji: true},
		app.ForumTag{Name: "Contratado", Emoji: "e2", HasEmoji: true},
		app.ForumTag{Name: "Est\u00e1gio", Emoji: "e3", HasEmoji: true},
		app.ForumTag{Name: "CLT", Emoji: "e4", HasEmoji: true},
		app.ForumTag{Name: "PJ"},
	)

	if err := app.RenameContractTags(t.Context(), forum, portugueseContractTagNames(t)); err != nil {
		t.Fatalf("RenameContractTags: %v", err)
	}

	want := []app.ForumTag{
		{Name: "CLT/Efetivo", Emoji: "e1", HasEmoji: true},
		{Name: "PJ/Freelancer", Emoji: "e2", HasEmoji: true},
		{Name: "Est\u00e1gio", Emoji: "e3", HasEmoji: true},
		{Name: "CLT", Emoji: "e4", HasEmoji: true},
		{Name: "PJ"},
	}
	if got := forum.ForumTags(); !slices.Equal(got, want) {
		t.Fatalf("forum tags = %+v, want %+v", got, want)
	}
}

func TestRenameContractTagsChangesNothingWhenAlreadyRenamed(t *testing.T) {
	forum := testkit.NewFakeTagForumWith(
		app.ForumTag{Name: "CLT/Efetivo", Emoji: "e1", HasEmoji: true},
		app.ForumTag{Name: "PJ/Freelancer", Emoji: "e2", HasEmoji: true},
		app.ForumTag{Name: "Est\u00e1gio", Emoji: "e3", HasEmoji: true},
	)

	if err := app.RenameContractTags(t.Context(), forum, portugueseContractTagNames(t)); err != nil {
		t.Fatalf("RenameContractTags: %v", err)
	}

	if forum.RenameCalls() != 0 {
		t.Fatalf("rename calls = %d, want 0", forum.RenameCalls())
	}
}

func operationsTagNames(t *testing.T) app.TagNames {
	t.Helper()
	messages := testkit.TagMessages()
	messages["post.tag.area.devops"] = "DevOps"
	messages["post.tag.shared.operations"] = "DevOps / Cloud / SRE"
	return tagNamesFor(t, messages)
}

func TestRenameOperationsTagRenamesTheDevOpsTagInPlaceAndKeepsTheOtherTags(t *testing.T) {
	forum := testkit.NewFakeTagForumWith(
		app.ForumTag{Name: "DevOps", Emoji: "e1", HasEmoji: true},
		app.ForumTag{Name: "Cloud", Emoji: "e2", HasEmoji: true},
		app.ForumTag{Name: "Infra / SRE"},
	)

	if err := app.RenameOperationsTag(t.Context(), forum, operationsTagNames(t)); err != nil {
		t.Fatalf("RenameOperationsTag: %v", err)
	}

	want := []app.ForumTag{
		{Name: "DevOps / Cloud / SRE", Emoji: "e1", HasEmoji: true},
		{Name: "Cloud", Emoji: "e2", HasEmoji: true},
		{Name: "Infra / SRE"},
	}
	if got := forum.ForumTags(); !slices.Equal(got, want) {
		t.Fatalf("forum tags = %+v, want %+v", got, want)
	}
}

func TestRenameOperationsTagChangesNothingWithoutTheDevOpsTag(t *testing.T) {
	forum := testkit.NewFakeTagForum("DevOps / Cloud / SRE", "Cloud")

	if err := app.RenameOperationsTag(t.Context(), forum, operationsTagNames(t)); err != nil {
		t.Fatalf("RenameOperationsTag: %v", err)
	}

	if forum.RenameCalls() != 0 {
		t.Fatalf("rename calls = %d, want 0", forum.RenameCalls())
	}
}

func TestRenameOperationsTagReportsTheTagItCannotRename(t *testing.T) {
	boom := errors.New("boom")
	failures := map[string]func(forum *testkit.FakeTagForum){
		"the forum cannot be read": func(f *testkit.FakeTagForum) { f.FailReadWith(boom) },
		"the rename fails":         func(f *testkit.FakeTagForum) { f.FailRenameWith(boom) },
	}
	for name, fail := range failures {
		t.Run(name, func(t *testing.T) {
			forum := testkit.NewFakeTagForum("DevOps")
			fail(forum)

			err := app.RenameOperationsTag(t.Context(), forum, operationsTagNames(t))

			var renameErr *app.OperationsTagRenameError
			if !errors.Is(err, boom) || !errors.As(err, &renameErr) || renameErr.Tag != "DevOps" {
				t.Fatalf("err = %v, want boom naming DevOps", err)
			}
		})
	}
}

func TestRenameOperationsTagDoesNotGiveTwoTagsTheSameName(t *testing.T) {
	forum := testkit.NewFakeTagForum("DevOps", "DevOps / Cloud / SRE")

	err := app.RenameOperationsTag(t.Context(), forum, operationsTagNames(t))

	var collision *app.TagNameCollisionError
	if !errors.As(err, &collision) || forum.RenameCalls() != 0 {
		t.Fatalf("err = %v with %d renames, want a TagNameCollisionError and none", err, forum.RenameCalls())
	}
}

func TestRenameContractTagsReportsFailedRenameWithTagNames(t *testing.T) {
	boom := errors.New("boom")
	forum := testkit.NewFakeTagForumWith(
		app.ForumTag{Name: "Empregado", Emoji: "e1", HasEmoji: true},
		app.ForumTag{Name: "Contratado", Emoji: "e2", HasEmoji: true},
	)
	forum.FailRenameWith(boom)

	err := app.RenameContractTags(t.Context(), forum, portugueseContractTagNames(t))

	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	var renameErr *app.ContractTagRenameError
	if !errors.As(err, &renameErr) || !slices.Equal(renameErr.Tags, []string{"Empregado", "Contratado"}) {
		t.Fatalf("err = %v, want ContractTagRenameError naming Empregado and Contratado", err)
	}
	if got, want := forum.TagNames(), []string{"Empregado", "Contratado"}; !slices.Equal(got, want) {
		t.Fatalf("forum tags = %v, want %v", got, want)
	}
}
