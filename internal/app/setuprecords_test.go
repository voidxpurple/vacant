package app_test

import (
	"errors"
	"testing"

	"vacant/internal/app"
)

func TestNewSetupRecord(t *testing.T) {
	tests := []struct {
		name                     string
		guildID, forumID, locale string
		wantErr                  bool
	}{
		{"english", "g", "f", app.LocaleEnglish, false},
		{"portuguese", "g", "f", app.LocalePortuguese, false},
		{"no guild", "", "f", app.LocaleEnglish, true},
		{"no forum", "g", "", app.LocaleEnglish, true},
		{"unknown locale", "g", "f", "fr", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := app.NewSetupRecord(tt.guildID, tt.forumID, tt.locale)
			if tt.wantErr {
				if !errors.Is(err, app.ErrInvalidSetupRecord) {
					t.Fatalf("error = %v, want ErrInvalidSetupRecord", err)
				}
				return
			}
			if err != nil || got.GuildID != tt.guildID || got.ForumID != tt.forumID || got.Locale != tt.locale {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}

func TestNewRoleRecord(t *testing.T) {
	tests := []struct {
		name    string
		kind    app.RoleKind
		value   string
		id      string
		wantErr bool
	}{
		{"area", app.RoleKindArea, "backend", "r", false},
		{"level", app.RoleKindLevel, "senior", "r", false},
		{"level value under area", app.RoleKindArea, "senior", "r", true},
		{"area value under level", app.RoleKindLevel, "backend", "r", true},
		{"unknown kind", app.RoleKind("team"), "backend", "r", true},
		{"no id", app.RoleKindArea, "backend", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := app.NewRoleRecord(tt.kind, tt.value, tt.id)
			if tt.wantErr {
				if !errors.Is(err, app.ErrInvalidRoleRecord) {
					t.Fatalf("error = %v, want ErrInvalidRoleRecord", err)
				}
				return
			}
			if err != nil || got.Kind != tt.kind || got.Value != tt.value || got.ID != tt.id {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}
