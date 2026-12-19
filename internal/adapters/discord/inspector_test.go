package discord_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	disgo "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/adapters/discord"
	"vacant/internal/testkit"
)

const (
	guildID      = snowflake.ID(1)
	botID        = snowflake.ID(500)
	botRoleID    = snowflake.ID(600)
	channelKind  = 15
	everyoneRole = guildID
)

type overwrite struct {
	ID    string `json:"id"`
	Type  int    `json:"type"`
	Allow string `json:"allow"`
	Deny  string `json:"deny"`
}

type inspectorServer struct {
	t          *testing.T
	kind       int
	everyone   disgo.Permissions
	botRole    disgo.Permissions
	overwrites []overwrite
	failing    bool
}

func bits(permissions ...disgo.Permissions) string {
	var all disgo.Permissions
	return strconv.FormatInt(int64(all.Add(permissions...)), 10)
}

func withZeroBits(overwrites []overwrite) []overwrite {
	filled := slices.Clone(overwrites)
	for i := range filled {
		if filled[i].Allow == "" {
			filled[i].Allow = "0"
		}
		if filled[i].Deny == "" {
			filled[i].Deny = "0"
		}
	}
	return filled
}

func (s *inspectorServer) check(err error) {
	if err != nil {
		s.t.Errorf("fake inspector server: %v", err)
	}
}

func (s *inspectorServer) reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	s.check(json.NewEncoder(w).Encode(body))
}

func (s *inspectorServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case s.failing:
		s.reply(w, http.StatusInternalServerError, map[string]any{"message": "boom", "code": 0})
	case strings.HasSuffix(path, fmt.Sprintf("/channels/%d", forumID)):
		s.reply(w, http.StatusOK, map[string]any{
			"id": fmt.Sprint(forumID), "type": s.kind, "guild_id": fmt.Sprint(guildID), "name": "jobs",
			"permission_overwrites": withZeroBits(s.overwrites), "available_tags": []any{},
		})
	case strings.HasSuffix(path, fmt.Sprintf("/guilds/%d/roles", guildID)):
		s.reply(w, http.StatusOK, []map[string]any{
			{"id": fmt.Sprint(everyoneRole), "name": "@everyone", "permissions": bits(s.everyone), "position": 0},
			{"id": fmt.Sprint(botRoleID), "name": "vacant", "permissions": bits(s.botRole), "position": 1},
		})
	case strings.HasSuffix(path, fmt.Sprintf("/guilds/%d/members/%d", guildID, botID)):
		s.reply(w, http.StatusOK, map[string]any{
			"user":  map[string]any{"id": fmt.Sprint(botID), "username": "vacant", "discriminator": "0"},
			"roles": []string{fmt.Sprint(botRoleID)},
		})
	default:
		s.reply(w, http.StatusNotFound, map[string]any{"message": "not found", "code": 0})
	}
}

func newInspector(t *testing.T, server *inspectorServer) *discord.ForumInspector {
	t.Helper()
	server.t = t
	if server.kind == 0 {
		server.kind = channelKind
	}
	srv := testkit.NewServer(t, server)
	client := clientFor(srv.URL)
	inspector, err := discord.NewForumInspector(forumID, botID, client, client, client)
	if err != nil {
		t.Fatalf("NewForumInspector: %v", err)
	}
	return inspector
}

var allRequired = []disgo.Permissions{
	disgo.PermissionViewChannel, disgo.PermissionSendMessages,
	disgo.PermissionSendMessagesInThreads, disgo.PermissionEmbedLinks,
	disgo.PermissionManageChannels, disgo.PermissionManageThreads,
}

func TestForumInspectorReportsManageThreadsWhenTheOtherFiveAreGranted(t *testing.T) {
	inspector := newInspector(t, &inspectorServer{botRole: disgo.Permissions(0).Add(allRequired[:5]...)})

	missing, err := inspector.MissingPermissions(t.Context())
	if err != nil {
		t.Fatalf("MissingPermissions: %v", err)
	}

	if !slices.Equal(missing, []string{"ManageThreads"}) {
		t.Fatalf("missing = %v, want [ManageThreads]", missing)
	}
}

func TestForumInspectorReportsEmbedLinksWhenTheOtherFiveAreGranted(t *testing.T) {
	fiveOfSix := disgo.PermissionViewChannel | disgo.PermissionSendMessages |
		disgo.PermissionSendMessagesInThreads | disgo.PermissionManageChannels |
		disgo.PermissionManageThreads
	inspector := newInspector(t, &inspectorServer{botRole: fiveOfSix})

	missing, err := inspector.MissingPermissions(t.Context())
	if err != nil {
		t.Fatalf("MissingPermissions: %v", err)
	}

	if !slices.Equal(missing, []string{"EmbedLinks"}) {
		t.Fatalf("missing = %v, want [EmbedLinks]", missing)
	}
}

func TestForumInspectorFindsNothingMissingWhenTheBotHasEverything(t *testing.T) {
	inspector := newInspector(t, &inspectorServer{botRole: disgo.Permissions(0).Add(allRequired...)})

	missing, err := inspector.MissingPermissions(t.Context())
	if err != nil {
		t.Fatalf("MissingPermissions: %v", err)
	}

	if len(missing) != 0 {
		t.Fatalf("missing = %v, want none", missing)
	}
}

func TestForumInspectorListsEachMissingPermissionInOrder(t *testing.T) {
	inspector := newInspector(t, &inspectorServer{
		everyone: disgo.PermissionViewChannel,
		botRole:  disgo.PermissionSendMessages,
	})

	missing, err := inspector.MissingPermissions(t.Context())
	if err != nil {
		t.Fatalf("MissingPermissions: %v", err)
	}

	want := []string{"SendMessagesInThreads", "EmbedLinks", "ManageChannels", "ManageThreads"}
	if !slices.Equal(missing, want) {
		t.Fatalf("missing = %v, want %v", missing, want)
	}
}

func TestForumInspectorTreatsAnAdministratorAsHavingEverything(t *testing.T) {
	inspector := newInspector(t, &inspectorServer{
		botRole:    disgo.PermissionAdministrator,
		overwrites: []overwrite{{ID: fmt.Sprint(everyoneRole), Type: 0, Deny: bits(allRequired...)}},
	})

	missing, err := inspector.MissingPermissions(t.Context())
	if err != nil {
		t.Fatalf("MissingPermissions: %v", err)
	}

	if len(missing) != 0 {
		t.Fatalf("missing = %v, want none for an administrator", missing)
	}
}

func TestForumInspectorAppliesTheChannelOverwritesInOrder(t *testing.T) {
	base := disgo.Permissions(0).Add(allRequired...)
	cases := map[string]struct {
		overwrites []overwrite
		want       []string
	}{
		"everyone denial": {
			overwrites: []overwrite{{ID: fmt.Sprint(everyoneRole), Type: 0, Deny: bits(disgo.PermissionSendMessages)}},
			want:       []string{"SendMessages"},
		},
		"role allow wins over the everyone denial": {
			overwrites: []overwrite{
				{ID: fmt.Sprint(everyoneRole), Type: 0, Deny: bits(disgo.PermissionSendMessages)},
				{ID: fmt.Sprint(botRoleID), Type: 0, Allow: bits(disgo.PermissionSendMessages)},
			},
			want: nil,
		},
		"member denial wins over the role allow": {
			overwrites: []overwrite{
				{ID: fmt.Sprint(botRoleID), Type: 0, Allow: bits(disgo.PermissionManageChannels)},
				{ID: fmt.Sprint(botID), Type: 1, Deny: bits(disgo.PermissionManageChannels)},
			},
			want: []string{"ManageChannels"},
		},
		"an overwrite of another role is ignored": {
			overwrites: []overwrite{{ID: "777", Type: 0, Deny: bits(allRequired...)}},
			want:       nil,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			inspector := newInspector(t, &inspectorServer{botRole: base, overwrites: tc.overwrites})

			missing, err := inspector.MissingPermissions(t.Context())
			if err != nil {
				t.Fatalf("MissingPermissions: %v", err)
			}

			if !slices.Equal(missing, tc.want) {
				t.Fatalf("missing = %v, want %v", missing, tc.want)
			}
		})
	}
}

func TestForumInspectorFailsWhenTheChannelIsNotAForum(t *testing.T) {
	inspector := newInspector(t, &inspectorServer{kind: 5})

	missing, err := inspector.MissingPermissions(t.Context())

	if !errors.Is(err, discord.ErrNotAForum) || missing != nil {
		t.Fatalf("MissingPermissions = %v, %v; want ErrNotAForum", missing, err)
	}
}

func TestForumInspectorReportsAFailingServer(t *testing.T) {
	inspector := newInspector(t, &inspectorServer{failing: true})

	missing, err := inspector.MissingPermissions(t.Context())

	if err == nil || missing != nil {
		t.Fatalf("MissingPermissions = %v, %v; want a failure", missing, err)
	}
}

func TestNewForumInspectorNeedsAClient(t *testing.T) {
	inspector, err := discord.NewForumInspector(forumID, botID, nil, nil, nil)
	if err == nil {
		t.Fatalf("NewForumInspector = %v, want an error", inspector)
	}
}
