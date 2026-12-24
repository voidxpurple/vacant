package testkit_test

import (
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func TestTagMessagesHoldADisplayNameForEveryTagKeyAndEveryArea(t *testing.T) {
	messages := testkit.TagMessages()

	if len(messages) != 24 {
		t.Fatalf("%d messages, want the 20 tags and the 4 areas that share one", len(messages))
	}
	keys := app.TagMessageKeys()
	for _, area := range domain.Areas() {
		keys = append(keys, app.AreaTagKey(area))
	}
	for _, key := range keys {
		if messages[key] == "" {
			t.Errorf("no display name for %s", key)
		}
	}
	if got := messages["post.tag.area.backend"]; got != testkit.TagName("backend") || got == "backend" {
		t.Errorf("backend display name = %q, want a name that differs from the catalog value", got)
	}
}
