package discord_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"vacant/internal/adapters/discord"
	"vacant/internal/testkit"
)

const roleUnknown = 10011

type rolesServer struct {
	t          *testing.T
	status     int
	code       int
	limited    int
	retryAfter string
	deletes    []string
}

func (s *rolesServer) reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.t.Errorf("fake roles server: %v", err)
	}
}

func (s *rolesServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	rolesPath := fmt.Sprintf("/guilds/%d/roles/", guildID)
	if r.Method != http.MethodDelete || !strings.Contains(path, rolesPath) {
		s.reply(w, http.StatusNotFound, map[string]any{"message": "not found", "code": 0})
		return
	}
	if s.limited > 0 {
		s.limited--
		if s.retryAfter != "" {
			w.Header().Set("Retry-After", s.retryAfter)
		}
		s.reply(w, http.StatusTooManyRequests, map[string]any{"message": "rate limited", "retry_after": 1, "global": false})
		return
	}
	if s.status != 0 {
		s.reply(w, s.status, map[string]any{"code": s.code, "message": "refused"})
		return
	}
	id := path[strings.LastIndex(path, "/")+1:]
	s.deletes = append(s.deletes, id)
	w.WriteHeader(http.StatusNoContent)
}

func newGuildRoles(t *testing.T, server *rolesServer) *discord.GuildRoles {
	t.Helper()
	roles, w := newGuildRolesWithWaits(t, server)
	if w == nil {
		t.Fatal("waits is nil")
	}
	return roles
}

func newGuildRolesWithWaits(t *testing.T, server *rolesServer) (*discord.GuildRoles, *waits) {
	t.Helper()
	server.t = t
	srv := testkit.NewServer(t, server)
	client := clientFor(srv.URL)
	w := &waits{}
	roles, err := discord.NewGuildRoles(client, defaultRetry(), w.wait)
	if err != nil {
		t.Fatalf("NewGuildRoles: %v", err)
	}
	return roles, w
}

func TestGuildRolesDeletesARoleAndTreatsMissingAsDeleted(t *testing.T) {
	server := &rolesServer{}
	roles := newGuildRoles(t, server)
	if err := roles.DeleteRole(t.Context(), fmt.Sprint(guildID), "777"); err != nil {
		t.Fatalf("DeleteRole: %v", err)
	}
	if !slices.Equal(server.deletes, []string{"777"}) {
		t.Fatalf("deletes = %v, want [777]", server.deletes)
	}

	unknown := newGuildRoles(t, &rolesServer{status: http.StatusNotFound, code: roleUnknown})
	if err := unknown.DeleteRole(t.Context(), fmt.Sprint(guildID), "778"); err != nil {
		t.Fatalf("DeleteRole unknown role = %v, want nil", err)
	}

	notFound := newGuildRoles(t, &rolesServer{status: http.StatusNotFound})
	if err := notFound.DeleteRole(t.Context(), fmt.Sprint(guildID), "779"); err != nil {
		t.Fatalf("DeleteRole 404 = %v, want nil", err)
	}
}

func TestGuildRolesRetriesOnRateLimitAndReturnsOtherErrors(t *testing.T) {
	server := &rolesServer{limited: 1, retryAfter: "2"}
	roles, w := newGuildRolesWithWaits(t, server)
	if err := roles.DeleteRole(t.Context(), fmt.Sprint(guildID), "777"); err != nil {
		t.Fatalf("DeleteRole after 429 = %v, want nil", err)
	}
	if !slices.Equal(w.durations, []time.Duration{2 * time.Second}) {
		t.Fatalf("waits = %v, want [2s]", w.durations)
	}

	forbidden := newGuildRoles(t, &rolesServer{status: http.StatusForbidden, code: 50013})
	if err := forbidden.DeleteRole(t.Context(), fmt.Sprint(guildID), "777"); err == nil {
		t.Fatal("DeleteRole 403 = nil, want error")
	}
}

func TestGuildRolesFailsOnABadId(t *testing.T) {
	roles := newGuildRoles(t, &rolesServer{})
	if err := roles.DeleteRole(t.Context(), "x", "1"); err == nil {
		t.Fatal("expected error for bad guild id")
	}
	if err := roles.DeleteRole(t.Context(), "1", "x"); err == nil {
		t.Fatal("expected error for bad role id")
	}
}

func TestNewGuildRolesValidatesInputs(t *testing.T) {
	client := clientFor("http://127.0.0.1:1")
	w := (&waits{}).wait
	cases := map[string]func() (*discord.GuildRoles, error){
		"guilds": func() (*discord.GuildRoles, error) { return discord.NewGuildRoles(nil, defaultRetry(), w) },
		"wait":   func() (*discord.GuildRoles, error) { return discord.NewGuildRoles(client, defaultRetry(), nil) },
		"attempts": func() (*discord.GuildRoles, error) {
			return discord.NewGuildRoles(client, discord.RetryPolicy{Backoff: 1}, w)
		},
		"backoff": func() (*discord.GuildRoles, error) {
			return discord.NewGuildRoles(client, discord.RetryPolicy{MaxAttempts: 1}, w)
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			if got, err := build(); err == nil || got != nil {
				t.Fatalf("NewGuildRoles = %v, %v; want error", got, err)
			}
		})
	}
}
