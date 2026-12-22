package discord_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	disgo "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

const (
	newLogChannelID     = "8888"
	textChannelKind     = 0
	existingLogChannel  = snowflake.ID(8887)
	forbiddenLogChannel = snowflake.ID(8886)
)

type logSetupServer struct {
	t          *testing.T
	botPerms   disgo.Permissions
	everyone   disgo.Permissions
	refuseCode int
	refuseText string
	created    []map[string]any
}

func (s *logSetupServer) reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.t.Errorf("fake log setup server: %v", err)
	}
}

func (s *logSetupServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(path, fmt.Sprintf("/channels/%d", existingLogChannel)):
		s.reply(w, http.StatusOK, map[string]any{
			"id": fmt.Sprint(existingLogChannel), "type": textChannelKind, "guild_id": fmt.Sprint(guildID), "name": "vacant-log",
		})
	case r.Method == http.MethodGet && strings.HasSuffix(path, fmt.Sprintf("/channels/%d", forbiddenLogChannel)):
		s.reply(w, http.StatusForbidden, map[string]any{"code": 50001, "message": "Missing Access"})
	case r.Method == http.MethodGet && strings.Contains(path, "/channels/"):
		s.reply(w, http.StatusNotFound, map[string]any{"code": 10003, "message": "Unknown Channel"})
	case r.Method == http.MethodGet && strings.HasSuffix(path, fmt.Sprintf("/guilds/%d/roles", guildID)):
		s.reply(w, http.StatusOK, []map[string]any{
			{"id": fmt.Sprint(everyoneRole), "name": "@everyone", "permissions": bits(s.everyone), "position": 0},
			{"id": fmt.Sprint(botRoleID), "name": "vacant", "permissions": bits(s.botPerms), "position": 1,
				"tags": map[string]any{"bot_id": fmt.Sprint(botID)}},
		})
	case r.Method == http.MethodGet && strings.HasSuffix(path, fmt.Sprintf("/guilds/%d/members/%d", guildID, botID)):
		s.reply(w, http.StatusOK, map[string]any{
			"user":  map[string]any{"id": fmt.Sprint(botID), "username": "vacant", "discriminator": "0"},
			"roles": []string{fmt.Sprint(botRoleID)},
		})
	case r.Method == http.MethodPost && strings.HasSuffix(path, fmt.Sprintf("/guilds/%d/channels", guildID)):
		body, err := io.ReadAll(r.Body)
		if err != nil {
			s.t.Errorf("read body: %v", err)
		}
		var sent map[string]any
		if err := json.Unmarshal(body, &sent); err != nil {
			s.t.Errorf("decode body: %v", err)
		}
		if s.refuseCode != 0 {
			s.reply(w, http.StatusForbidden, map[string]any{"code": s.refuseCode, "message": s.refuseText})
			return
		}
		s.created = append(s.created, sent)
		s.reply(w, http.StatusCreated, map[string]any{
			"id": newLogChannelID, "type": textChannelKind, "guild_id": fmt.Sprint(guildID), "name": sent["name"],
			"permission_overwrites": []any{},
		})
	default:
		s.reply(w, http.StatusNotFound, map[string]any{"message": "not found", "code": 0})
	}
}

func newLogChannelSetup(t *testing.T, server *logSetupServer, bot snowflake.ID) *discord.LogChannelSetup {
	t.Helper()
	server.t = t
	srv := testkit.NewServer(t, server)
	client := clientFor(srv.URL)
	setup, err := discord.NewLogChannelSetup(bot, client, client, client)
	if err != nil {
		t.Fatalf("NewLogChannelSetup: %v", err)
	}
	return setup
}

func TestLogChannelSetupCreatesAPrivateTextChannelWithTwoOverwrites(t *testing.T) {
	server := &logSetupServer{}
	setup := newLogChannelSetup(t, server, botID)

	id, err := setup.CreateLogChannel(t.Context(), fmt.Sprint(guildID), "vacant-log")
	if err != nil || id != newLogChannelID {
		t.Fatalf("CreateLogChannel = %q, %v; want %q", id, err, newLogChannelID)
	}

	if len(server.created) != 1 {
		t.Fatalf("created %d channels, want 1", len(server.created))
	}
	sent := server.created[0]
	if sent["name"] != "vacant-log" || sent["type"] != float64(textChannelKind) {
		t.Fatalf("sent = %v, want a text channel named vacant-log", sent)
	}
	overwrites, isList := sent["permission_overwrites"].([]any)
	if !isList || len(overwrites) != 2 {
		t.Fatalf("overwrites = %v, want 2", overwrites)
	}
	allow, deny := overwriteOf(t, overwrites, fmt.Sprint(everyoneRole))
	if allow != 0 || deny != disgo.PermissionViewChannel {
		t.Fatalf("everyone allow=%d deny=%d, want allow=0 and View Channel denied", allow, deny)
	}
	allow, deny = overwriteOf(t, overwrites, fmt.Sprint(botRoleID))
	wantAllow := disgo.PermissionViewChannel | disgo.PermissionSendMessages
	if allow != wantAllow || deny != 0 {
		t.Fatalf("bot role allow=%d deny=%d, want allow=%d deny=0", allow, deny, wantAllow)
	}
}

func TestLogChannelSetupChecksTheThreeGuildPermissions(t *testing.T) {
	server := &logSetupServer{everyone: disgo.PermissionViewChannel, botPerms: disgo.PermissionSendMessages}
	setup := newLogChannelSetup(t, server, botID)

	missing, err := setup.MissingPermissions(t.Context(), fmt.Sprint(guildID))
	if err != nil {
		t.Fatalf("MissingPermissions: %v", err)
	}
	if !slices.Equal(missing, []string{"ManageChannels"}) {
		t.Fatalf("missing = %v, want [ManageChannels]", missing)
	}
}

func TestLogChannelSetupTreatsAdministratorAsHavingAllGuildPermissions(t *testing.T) {
	server := &logSetupServer{botPerms: disgo.PermissionAdministrator}
	setup := newLogChannelSetup(t, server, botID)

	missing, err := setup.MissingPermissions(t.Context(), fmt.Sprint(guildID))
	if err != nil {
		t.Fatalf("MissingPermissions: %v", err)
	}
	if len(missing) != 0 {
		t.Fatalf("missing = %v, want none", missing)
	}
}

func TestLogChannelSetupChecksExistingUnknownAndRefusedChannels(t *testing.T) {
	setup := newLogChannelSetup(t, &logSetupServer{}, botID)

	exists, err := setup.ChannelExists(t.Context(), fmt.Sprint(existingLogChannel))
	if err != nil || !exists {
		t.Fatalf("existing ChannelExists = %v, %v; want true, nil", exists, err)
	}

	exists, err = setup.ChannelExists(t.Context(), "99999")
	if err != nil || exists {
		t.Fatalf("unknown ChannelExists = %v, %v; want false, nil", exists, err)
	}

	exists, err = setup.ChannelExists(t.Context(), fmt.Sprint(forbiddenLogChannel))
	var refused *app.LogChannelRefusedError
	if !errors.As(err, &refused) || exists || refused.Code != 50001 || refused.Message != "Missing Access" {
		t.Fatalf("forbidden ChannelExists = %v, %v; want 50001 Missing Access", exists, err)
	}
}

func TestLogChannelSetupReturnsDiscordRefusalOnCreate(t *testing.T) {
	server := &logSetupServer{refuseCode: 50013, refuseText: "Missing Permissions"}
	setup := newLogChannelSetup(t, server, botID)

	id, err := setup.CreateLogChannel(t.Context(), fmt.Sprint(guildID), "vacant-log")
	var refused *app.LogChannelRefusedError
	if !errors.As(err, &refused) || id != "" || refused.Code != 50013 || refused.Message != "Missing Permissions" {
		t.Fatalf("CreateLogChannel = %q, %v; want 50013 Missing Permissions", id, err)
	}
}

func TestLogChannelSetupFailsWhenBotHasNoRole(t *testing.T) {
	setup := newLogChannelSetup(t, &logSetupServer{}, botID+1)

	id, err := setup.CreateLogChannel(t.Context(), fmt.Sprint(guildID), "vacant-log")
	if err == nil || id != "" {
		t.Fatalf("CreateLogChannel = %q, %v; want error when bot has no role", id, err)
	}
}

func TestNewLogChannelSetupNeedsItsClients(t *testing.T) {
	if s, err := discord.NewLogChannelSetup(botID, nil, nil, nil); err == nil || s != nil {
		t.Fatalf("NewLogChannelSetup = %v, %v; want an error", s, err)
	}
}
