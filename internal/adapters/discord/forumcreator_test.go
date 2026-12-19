package discord_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	disgo "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

const newForumID = "4242"

type creatorServer struct {
	t          *testing.T
	community  bool
	refuseCode int
	refuseText string
	created    []map[string]any
}

func (s *creatorServer) reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.t.Errorf("fake creator server: %v", err)
	}
}

func (s *creatorServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(path, fmt.Sprintf("/guilds/%d/roles", guildID)):
		s.reply(w, http.StatusOK, []map[string]any{
			{"id": fmt.Sprint(everyoneRole), "name": "@everyone", "permissions": "0", "position": 0},
			{"id": "700", "name": "other", "permissions": "0", "position": 1, "tags": map[string]any{"bot_id": "9"}},
			{"id": fmt.Sprint(botRoleID), "name": "vacant", "permissions": "0", "position": 2,
				"tags": map[string]any{"bot_id": fmt.Sprint(botID)}},
		})
	case r.Method == http.MethodGet && strings.HasSuffix(path, fmt.Sprintf("/guilds/%d", guildID)):
		features := []string{}
		if s.community {
			features = append(features, "COMMUNITY")
		}
		s.reply(w, http.StatusOK, map[string]any{"id": fmt.Sprint(guildID), "name": "g", "features": features})
	case r.Method == http.MethodPost && strings.HasSuffix(path, fmt.Sprintf("/guilds/%d/channels", guildID)):
		body, err := io.ReadAll(r.Body)
		if err != nil {
			s.t.Errorf("read the body: %v", err)
		}
		var sent map[string]any
		if err := json.Unmarshal(body, &sent); err != nil {
			s.t.Errorf("decode the body: %v", err)
		}
		if s.refuseCode != 0 {
			s.reply(w, http.StatusForbidden, map[string]any{"code": s.refuseCode, "message": s.refuseText})
			return
		}
		s.created = append(s.created, sent)
		s.reply(w, http.StatusCreated, map[string]any{
			"id": newForumID, "type": channelKind, "guild_id": fmt.Sprint(guildID), "name": sent["name"],
			"permission_overwrites": []any{}, "available_tags": []any{},
		})
	default:
		s.reply(w, http.StatusNotFound, map[string]any{"message": "not found", "code": 0})
	}
}

func newCreator(t *testing.T, server *creatorServer, bot snowflake.ID) *discord.ForumCreator {
	t.Helper()
	server.t = t
	srv := testkit.NewServer(t, server)
	client := clientFor(srv.URL)
	creator, err := discord.NewForumCreator(bot, client)
	if err != nil {
		t.Fatalf("NewForumCreator: %v", err)
	}
	return creator
}

func overwriteOf(t *testing.T, overwrites []any, id string) (disgo.Permissions, disgo.Permissions) {
	t.Helper()
	for _, entry := range overwrites {
		item, ok := entry.(map[string]any)
		if !ok || item["id"] != id {
			continue
		}
		allow, err := strconv.ParseInt(fmt.Sprint(item["allow"]), 10, 64)
		if err != nil {
			t.Fatalf("allow of %s: %v", id, err)
		}
		deny, err := strconv.ParseInt(fmt.Sprint(item["deny"]), 10, 64)
		if err != nil {
			t.Fatalf("deny of %s: %v", id, err)
		}
		if item["type"] != float64(0) {
			t.Fatalf("overwrite %s has type %v, want 0 (role)", id, item["type"])
		}
		return disgo.Permissions(allow), disgo.Permissions(deny)
	}
	t.Fatalf("no overwrite for %s in %v", id, overwrites)
	return 0, 0
}

func TestForumCreatorCreatesAForumWithTheTwoOverwrites(t *testing.T) {
	server := &creatorServer{community: true}
	creator := newCreator(t, server, botID)

	id, err := creator.CreateForum(t.Context(), fmt.Sprint(guildID), "jobs")
	if err != nil || id != newForumID {
		t.Fatalf("CreateForum = %q, %v; want %q", id, err, newForumID)
	}

	if len(server.created) != 1 {
		t.Fatalf("created %d channels, want 1", len(server.created))
	}
	sent := server.created[0]
	if sent["name"] != "jobs" || sent["type"] != float64(channelKind) {
		t.Fatalf("sent = %v, want a forum named jobs", sent)
	}
	overwrites, isList := sent["permission_overwrites"].([]any)
	if !isList || len(overwrites) != 2 {
		t.Fatalf("overwrites = %v, want 2", overwrites)
	}
	allow, deny := overwriteOf(t, overwrites, fmt.Sprint(everyoneRole))
	if allow != disgo.PermissionViewChannel ||
		deny != disgo.PermissionSendMessages|disgo.PermissionSendMessagesInThreads {
		t.Fatalf("everyone allow=%d deny=%d, want View Channel allowed and both sends denied", allow, deny)
	}
	allow, deny = overwriteOf(t, overwrites, fmt.Sprint(botRoleID))
	want := disgo.PermissionViewChannel | disgo.PermissionSendMessages | disgo.PermissionSendMessagesInThreads |
		disgo.PermissionEmbedLinks | disgo.PermissionManageChannels | disgo.PermissionManageThreads |
		disgo.PermissionMentionEveryone
	if allow != want || deny != 0 {
		t.Fatalf("bot role allow=%d deny=%d, want allow=%d", allow, deny, want)
	}
}

func TestForumCreatorNamesTheMissingPermissionWhenDiscordRefuses(t *testing.T) {
	server := &creatorServer{community: true, refuseCode: 50013, refuseText: "Missing Permissions"}
	creator := newCreator(t, server, botID)

	id, err := creator.CreateForum(t.Context(), fmt.Sprint(guildID), "jobs")

	var refused *app.ForumRefusedError
	if !errors.As(err, &refused) || *refused != (app.ForumRefusedError{Code: 50013, Message: "Missing Permissions"}) || id != "" {
		t.Fatalf("CreateForum = %q, %v, want the Discord code and message", id, err)
	}
}

func TestForumCreatorNamesTheCommunityReasonForAGuildWithoutIt(t *testing.T) {
	server := &creatorServer{community: false, refuseCode: 50024, refuseText: "Cannot execute action on this channel type"}
	creator := newCreator(t, server, botID)

	id, err := creator.CreateForum(t.Context(), fmt.Sprint(guildID), "jobs")

	var refused *app.ForumRefusedError
	if !errors.As(err, &refused) || !refused.NotCommunity || id != "" {
		t.Fatalf("CreateForum = %q, %v, want the Community reason", id, err)
	}
}

func TestForumCreatorFailsWhenTheBotHasNoRole(t *testing.T) {
	server := &creatorServer{community: true}
	creator := newCreator(t, server, botID+1)

	id, err := creator.CreateForum(t.Context(), fmt.Sprint(guildID), "jobs")

	var refused *app.ForumRefusedError
	if err == nil || errors.As(err, &refused) || len(server.created) != 0 || id != "" {
		t.Fatalf("CreateForum = %q, %v, want a plain failure and no channel", id, err)
	}
}

func TestForumCreatorRefusesAGuildIdThatIsNotASnowflake(t *testing.T) {
	creator := newCreator(t, &creatorServer{}, botID)

	if id, err := creator.CreateForum(t.Context(), "not-an-id", "jobs"); err == nil {
		t.Fatalf("CreateForum = %q, want an error", id)
	}
}

func TestNewForumCreatorNeedsItsClient(t *testing.T) {
	if creator, err := discord.NewForumCreator(botID, nil); err == nil {
		t.Fatalf("NewForumCreator = %v, want an error", creator)
	}
}
