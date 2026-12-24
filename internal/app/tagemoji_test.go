package app_test

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

func TestNewTagEmojiBuildsTheCharacterOfEachCodePoint(t *testing.T) {
	table := testkit.TagCodePoints()
	table["post.tag.area.backend"] = "U+1F529"
	table["post.tag.shared.operations"] = "U+26C5"

	emoji, err := app.NewTagEmoji(table)
	if err != nil {
		t.Fatalf("NewTagEmoji: %v", err)
	}

	if got := emoji.Of("post.tag.area.backend"); got != "\U0001F529" {
		t.Fatalf("backend emoji = %q, want U+1F529", got)
	}
	if got := emoji.Of("post.tag.shared.operations"); got != "⛅" {
		t.Fatalf("operations emoji = %q, want U+26C5", got)
	}
}

func TestNewTagEmojiRejectsATableThatIsNotTheTwentyDistinctSingleCodePoints(t *testing.T) {
	tests := map[string]func(map[string]string){
		"a missing tag":         func(table map[string]string) { delete(table, "post.tag.area.qa") },
		"an extra key":          func(table map[string]string) { table["post.tag.area.extra"] = "U+1F600" },
		"a repeated emoji":      func(table map[string]string) { table["post.tag.area.qa"] = table["post.tag.area.backend"] },
		"no U+ prefix":          func(table map[string]string) { table["post.tag.area.qa"] = "1F41B" },
		"lowercase hex":         func(table map[string]string) { table["post.tag.area.qa"] = "U+1f41b" },
		"two code points":       func(table map[string]string) { table["post.tag.area.qa"] = "U+1F41B U+1F41B" },
		"not hex":               func(table map[string]string) { table["post.tag.area.qa"] = "U+ZZZZ" },
		"past the last point":   func(table map[string]string) { table["post.tag.area.qa"] = "U+110000" },
		"a surrogate":           func(table map[string]string) { table["post.tag.area.qa"] = "U+D800" },
		"a variation selector":  func(table map[string]string) { table["post.tag.area.qa"] = "U+FE0F" },
		"a zero width joiner":   func(table map[string]string) { table["post.tag.area.qa"] = "U+200D" },
		"the character itself":  func(table map[string]string) { table["post.tag.area.qa"] = "\U0001F41B" },
		"an empty code point":   func(table map[string]string) { table["post.tag.area.qa"] = "" },
		"a text variation mark": func(table map[string]string) { table["post.tag.area.qa"] = "U+FE0E" },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			table := maps.Clone(testkit.TagCodePoints())
			mutate(table)

			emoji, err := app.NewTagEmoji(table)

			if !errors.Is(err, app.ErrInvalidTagEmoji) || emoji.Of("post.tag.area.backend") != "" {
				t.Fatalf("NewTagEmoji = %+v, %v; want ErrInvalidTagEmoji and no table", emoji, err)
			}
		})
	}
}

func TestTagNamesPairEachNameWithItsEmoji(t *testing.T) {
	names := tagNamesFor(t, testkit.TagMessages())
	emoji := testkit.TagEmoji(t)

	tags := names.Tags(emoji)

	if len(tags) != 20 {
		t.Fatalf("%d tags, want 20", len(tags))
	}
	got := make([]string, len(tags))
	seen := map[string]bool{}
	for i, tag := range tags {
		got[i] = tag.Name
		if tag.Emoji == "" || seen[tag.Emoji] {
			t.Fatalf("tag %q has emoji %q, want one that no other tag has", tag.Name, tag.Emoji)
		}
		seen[tag.Emoji] = true
	}
	if !slices.Equal(got, names.All()) {
		t.Fatalf("names = %v, want %v", got, names.All())
	}
}
