package discord_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	disgo "github.com/disgoorg/disgo/discord"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

const (
	rolesForumID = 2000
	rolesNewID   = "9001"
	roleLimit    = 30005
	roleUnknown  = 10011
)

type rolesServer struct {
	t         *testing.T
	everyone  disgo.Permissions
	botRole   disgo.Permissions
	botRank   int
	overwrite *overwrite
	refuse    int
	creates   []map[string]any
	updates   []map[string]any
	deletes   []string
}

func (s *rolesServer) reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.t.Errorf("fake roles server: %v", err)
	}
}

func (s *rolesServer) decode(r *http.Request) map[string]any {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		s.t.Errorf("decode the body: %v", err)
	}
	return body
}

func (s *rolesServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	rolesPath := fmt.Sprintf("/guilds/%d/roles", guildID)
	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(path, fmt.Sprintf("/channels/%d", rolesForumID)):
		overwrites := []overwrite{}
		if s.overwrite != nil {
			overwrites = withZeroBits([]overwrite{*s.overwrite})
		}
		s.reply(w, http.StatusOK, map[string]any{
			"id": fmt.Sprint(rolesForumID), "type": channelKind, "guild_id": fmt.Sprint(guildID), "name": "jobs",
			"permission_overwrites": overwrites, "available_tags": []any{},
		})
	case r.Method == http.MethodGet && strings.HasSuffix(path, rolesPath):
		s.reply(w, http.StatusOK, []map[string]any{
			{"id": fmt.Sprint(everyoneRole), "name": "@everyone", "permissions": bits(s.everyone), "position": 0},
			{"id": fmt.Sprint(botRoleID), "name": "vacant", "permissions": bits(s.botRole), "position": s.botRank},
			{"id": "700", "name": "extra", "permissions": "0", "position": s.botRank + 3},
		})
	case r.Method == http.MethodGet && strings.HasSuffix(path, fmt.Sprintf("/guilds/%d/members/%d", guildID, botID)):
		s.reply(w, http.StatusOK, map[string]any{
			"user":  map[string]any{"id": fmt.Sprint(botID), "username": "vacant", "discriminator": "0"},
			"roles": []string{fmt.Sprint(botRoleID)},
		})
	case r.Method == http.MethodPost && strings.HasSuffix(path, rolesPath):
		body := s.decode(r)
		if s.refuse != 0 {
			s.reply(w, http.StatusBadRequest, map[string]any{"code": s.refuse, "message": "Maximum number of guild roles reached (250)"})
			return
		}
		s.creates = append(s.creates, body)
		s.reply(w, http.StatusOK, map[string]any{"id": rolesNewID, "name": body["name"], "permissions": "0", "position": 1})
	case r.Method == http.MethodPatch && strings.Contains(path, rolesPath+"/"):
		body := s.decode(r)
		body["id"] = path[strings.LastIndex(path, "/")+1:]
		s.updates = append(s.updates, body)
		s.reply(w, http.StatusOK, map[string]any{"id": body["id"], "name": body["name"], "permissions": "0", "position": 1})
	case r.Method == http.MethodDelete && strings.Contains(path, rolesPath+"/"):
		id := path[strings.LastIndex(path, "/")+1:]
		if s.refuse == roleUnknown {
			s.reply(w, http.StatusNotFound, map[string]any{"code": roleUnknown, "message": "Unknown Role"})
			return
		}
		s.deletes = append(s.deletes, id)
		w.WriteHeader(http.StatusNoContent)
	default:
		s.reply(w, http.StatusNotFound, map[string]any{"message": "not found", "code": 0})
	}
}

func newGuildRoles(t *testing.T, server *rolesServer) *discord.GuildRoles {
	t.Helper()
	server.t = t
	srv := testkit.NewServer(t, server)
	client := clientFor(srv.URL)
	roles, err := discord.NewGuildRoles(botID, client, client, client)
	if err != nil {
		t.Fatalf("NewGuildRoles: %v", err)
	}
	return roles
}

func TestGuildRolesReportsTheRolesOfTheGuildWithTheirPositions(t *testing.T) {
	roles := newGuildRoles(t, &rolesServer{botRank: 4})

	got, err := roles.Roles(t.Context(), fmt.Sprint(guildID))
	position, positionErr := roles.BotPosition(t.Context(), fmt.Sprint(guildID))

	if err != nil || positionErr != nil {
		t.Fatalf("errors = %v, %v", err, positionErr)
	}
	if len(got) != 3 || got[2] != (app.GuildRole{ID: "700", Name: "extra", Position: 7}) {
		t.Fatalf("roles = %+v, want 3 with extra at 7", got)
	}
	if position != 4 {
		t.Fatalf("bot position = %d, want 4", position)
	}
}

func TestGuildRolesCreatesARoleThatGrantsNothingAndCannotBePinged(t *testing.T) {
	server := &rolesServer{}
	roles := newGuildRoles(t, server)

	id, err := roles.CreateRole(t.Context(), fmt.Sprint(guildID), "Backend")

	if err != nil || id != rolesNewID {
		t.Fatalf("CreateRole = %q, %v; want %q", id, err, rolesNewID)
	}
	if len(server.creates) != 1 {
		t.Fatalf("sent %d creates, want 1", len(server.creates))
	}
	sent := server.creates[0]
	if sent["name"] != "Backend" || sent["permissions"] != "0" || sent["hoist"] == true || sent["mentionable"] == true {
		t.Fatalf("sent = %v, want name Backend, permissions \"0\", no hoist, not mentionable", sent)
	}
}

func TestGuildRolesNamesTheRoleLimitWhenDiscordRefusesWith30005(t *testing.T) {
	roles := newGuildRoles(t, &rolesServer{refuse: roleLimit})

	id, err := roles.CreateRole(t.Context(), fmt.Sprint(guildID), "Backend")

	if !errors.Is(err, app.ErrRoleLimit) || id != "" {
		t.Fatalf("CreateRole = %q, %v; want ErrRoleLimit", id, err)
	}
}

func TestGuildRolesRenamesOnlyTheName(t *testing.T) {
	server := &rolesServer{}
	roles := newGuildRoles(t, server)

	err := roles.RenameRole(t.Context(), fmt.Sprint(guildID), "777", "Senior")

	if err != nil {
		t.Fatalf("RenameRole: %v", err)
	}
	if len(server.updates) != 1 || server.updates[0]["id"] != "777" || len(server.updates[0]) != 2 ||
		server.updates[0]["name"] != "Senior" {
		t.Fatalf("updates = %v, want one that sets only the name of 777", server.updates)
	}
}

func TestGuildRolesDeletesARoleAndTreatsAnUnknownRoleAsDeleted(t *testing.T) {
	server := &rolesServer{}
	roles := newGuildRoles(t, server)

	err := roles.DeleteRole(t.Context(), fmt.Sprint(guildID), "777")
	gone := newGuildRoles(t, &rolesServer{refuse: roleUnknown})
	goneErr := gone.DeleteRole(t.Context(), fmt.Sprint(guildID), "778")

	if err != nil || goneErr != nil {
		t.Fatalf("errors = %v, %v; want none", err, goneErr)
	}
	if !slices.Equal(server.deletes, []string{"777"}) {
		t.Fatalf("deletes = %v, want [777]", server.deletes)
	}
}

func TestGuildRolesNamesManageRolesAndMentionEveryoneWhenTheBotLacksThem(t *testing.T) {
	cases := []struct {
		name   string
		server *rolesServer
		want   []string
	}{
		{"none", &rolesServer{}, []string{"ManageRoles", "MentionEveryone"}},
		{"manage roles only", &rolesServer{botRole: disgo.PermissionManageRoles}, []string{"MentionEveryone"}},
		{"mention everyone only", &rolesServer{everyone: disgo.PermissionMentionEveryone}, []string{"ManageRoles"}},
		{"both", &rolesServer{botRole: disgo.PermissionManageRoles | disgo.PermissionMentionEveryone}, nil},
		{"administrator", &rolesServer{botRole: disgo.PermissionAdministrator}, nil},
		{
			"mention everyone denied in the forum",
			&rolesServer{
				botRole: disgo.PermissionManageRoles | disgo.PermissionMentionEveryone,
				overwrite: &overwrite{
					ID: fmt.Sprint(botRoleID), Type: 0, Deny: bits(disgo.PermissionMentionEveryone),
				},
			},
			[]string{"MentionEveryone"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			roles := newGuildRoles(t, tc.server)

			got, err := roles.MissingPermissions(t.Context(), fmt.Sprint(guildID), fmt.Sprint(rolesForumID))

			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("MissingPermissions = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

func TestGuildRolesFailsOnABadId(t *testing.T) {
	roles := newGuildRoles(t, &rolesServer{})
	ctx := t.Context()

	listed, rolesErr := roles.Roles(ctx, "x")
	position, positionErr := roles.BotPosition(ctx, "x")
	missing, missingErr := roles.MissingPermissions(ctx, "x", "1")
	forumMissing, forumErr := roles.MissingPermissions(ctx, "1", "x")
	created, createErr := roles.CreateRole(ctx, "x", "a")
	renameErr := roles.RenameRole(ctx, "x", "1", "a")
	badRoleErr := roles.RenameRole(ctx, "1", "x", "a")
	deleteErr := roles.DeleteRole(ctx, "x", "1")
	badDeleteErr := roles.DeleteRole(ctx, "1", "x")

	if listed != nil || position != 0 || missing != nil || forumMissing != nil || created != "" {
		t.Fatalf("results = %v %d %v %v %q, want none", listed, position, missing, forumMissing, created)
	}
	for i, err := range []error{rolesErr, positionErr, missingErr, forumErr, createErr, renameErr, badRoleErr, deleteErr, badDeleteErr} {
		if err == nil {
			t.Errorf("call %d succeeded with a bad id", i)
		}
	}
}

func TestNewGuildRolesNeedsEveryClient(t *testing.T) {
	roles, err := discord.NewGuildRoles(botID, nil, nil, nil)

	if err == nil || roles != nil {
		t.Fatalf("NewGuildRoles = %v, %v; want an error", roles, err)
	}
}
