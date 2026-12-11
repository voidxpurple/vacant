package discord_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

type tagRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Moderated bool   `json:"moderated"`
	EmojiName string `json:"emoji_name,omitempty"`
}

type tagServer struct {
	t       *testing.T
	mu      sync.Mutex
	tags    []tagRecord
	kind    int
	patches [][]tagRecord
	nextID  int
	failing bool

	ignorePatch bool
}

func newTagServer(tags ...tagRecord) *tagServer {
	return &tagServer{tags: tags, kind: 15, nextID: 100}
}

func (s *tagServer) check(err error) {
	if err != nil {
		s.t.Errorf("fake tag server: %v", err)
	}
}

func (s *tagServer) reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	s.check(json.NewEncoder(w).Encode(body))
}

func (s *tagServer) channel() map[string]any {
	return map[string]any{
		"id": fmt.Sprint(forumID), "type": s.kind, "guild_id": "1", "name": "jobs",
		"available_tags": s.tags,
	}
}

func (s *tagServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failing {
		s.reply(w, http.StatusInternalServerError, map[string]any{"message": "boom", "code": 0})
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.reply(w, http.StatusOK, s.channel())
	case http.MethodPatch:
		var body struct {
			AvailableTags []tagRecord `json:"available_tags"`
		}
		s.check(json.NewDecoder(r.Body).Decode(&body))
		s.patches = append(s.patches, body.AvailableTags)
		if s.ignorePatch {
			s.reply(w, http.StatusOK, s.channel())
			return
		}
		next := make([]tagRecord, 0, len(body.AvailableTags))
		for _, tag := range body.AvailableTags {
			if tag.ID == "" || tag.ID == "0" {
				s.nextID++
				tag.ID = fmt.Sprint(s.nextID)
			}
			next = append(next, tag)
		}
		s.tags = next
		s.reply(w, http.StatusOK, s.channel())
	default:
		s.reply(w, http.StatusMethodNotAllowed, map[string]any{"message": "no", "code": 0})
	}
}

func (s *tagServer) patchCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.patches)
}

func (s *tagServer) lastPatch() []tagRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.patches[len(s.patches)-1])
}

func (s *tagServer) names() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, len(s.tags))
	for i, tag := range s.tags {
		names[i] = tag.Name
	}
	return names
}

func newForumTags(t *testing.T, server *tagServer) *discord.ForumTags {
	t.Helper()
	server.t = t
	srv := testkit.NewServer(t, server)
	tags, err := discord.NewForumTags(forumID, clientFor(srv.URL))
	if err != nil {
		t.Fatalf("NewForumTags: %v", err)
	}
	return tags
}

func TestForumTagsListsTheNamesOfTheForum(t *testing.T) {
	server := newTagServer(tagRecord{ID: "11", Name: "backend"}, tagRecord{ID: "12", Name: "remote"})
	tags := newForumTags(t, server)

	got, err := tags.Tags(t.Context())
	if err != nil {
		t.Fatalf("Tags: %v", err)
	}

	if want := []string{"backend", "remote"}; !slices.Equal(got, want) {
		t.Fatalf("Tags = %v, want %v", got, want)
	}
}

func TestForumTagsAddKeepsTheExistingTagsWithTheirIdentity(t *testing.T) {
	existing := tagRecord{ID: "11", Name: "legacy", Moderated: true, EmojiName: "x"}
	server := newTagServer(existing, tagRecord{ID: "12", Name: "backend"})
	tags := newForumTags(t, server)

	if err := tags.AddTags(t.Context(), []string{"remote", "CLT"}); err != nil {
		t.Fatalf("AddTags: %v", err)
	}

	sent := server.lastPatch()
	if len(sent) != 4 {
		t.Fatalf("sent %d tags, want 4: %v", len(sent), sent)
	}
	if sent[0] != existing {
		t.Fatalf("existing tag sent as %+v, want %+v", sent[0], existing)
	}
	if sent[1].ID != "12" || sent[1].Name != "backend" {
		t.Fatalf("second tag sent as %+v, want its id kept", sent[1])
	}
	for _, added := range sent[2:] {
		if added.ID != "0" && added.ID != "" {
			t.Fatalf("new tag %q sent with id %q, want none", added.Name, added.ID)
		}
	}
	if got, want := server.names(), []string{"legacy", "backend", "remote", "CLT"}; !slices.Equal(got, want) {
		t.Fatalf("forum tags = %v, want %v", got, want)
	}
}

func TestSyncTagsOnTheDiscordForumLeavesNineteenTagsAfterTwoRuns(t *testing.T) {
	server := newTagServer()
	useCase := app.NewSyncTags(newForumTags(t, server))

	first, err := useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("first Run: %v", err)
	}
	second, err := useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if got := server.names(); len(got) != 19 {
		t.Fatalf("forum has %d tags, want 19: %v", len(got), got)
	}
	if len(first.Created) != 19 || len(second.Created) != 0 {
		t.Fatalf("created %d then %d tags, want 19 then 0", len(first.Created), len(second.Created))
	}
	if n := server.patchCount(); n != 1 {
		t.Fatalf("forum was updated %d times, want 1", n)
	}
}

func TestForumTagsFailWhenTheChannelIsNotAForum(t *testing.T) {
	server := newTagServer()
	server.kind = 0
	tags := newForumTags(t, server)

	names, readErr := tags.Tags(t.Context())
	addErr := tags.AddTags(t.Context(), []string{"backend"})

	if !errors.Is(readErr, discord.ErrNotAForum) || !errors.Is(addErr, discord.ErrNotAForum) {
		t.Fatalf("errors = %v and %v, want ErrNotAForum", readErr, addErr)
	}
	if names != nil {
		t.Fatalf("Tags = %v, want none", names)
	}
	if server.patchCount() != 0 {
		t.Fatal("a channel that is not a forum was updated")
	}
}

func TestForumTagsReportAFailingServer(t *testing.T) {
	server := newTagServer()
	server.failing = true
	tags := newForumTags(t, server)

	names, readErr := tags.Tags(t.Context())
	addErr := tags.AddTags(t.Context(), []string{"backend"})

	if readErr == nil || names != nil {
		t.Fatalf("Tags = %v, %v; want a failure", names, readErr)
	}
	if addErr == nil {
		t.Fatal("AddTags succeeded, want a failure")
	}
}

func TestForumTagsFailWhenDiscordDoesNotKeepTheTags(t *testing.T) {
	server := newTagServer()
	server.ignorePatch = true
	tags := newForumTags(t, server)

	err := tags.AddTags(t.Context(), []string{"backend"})

	if !errors.Is(err, discord.ErrTagsNotApplied) {
		t.Fatalf("error = %v, want ErrTagsNotApplied", err)
	}
}

func TestNewForumTagsNeedsAChannelsClient(t *testing.T) {
	tags, err := discord.NewForumTags(forumID, nil)
	if err == nil {
		t.Fatalf("NewForumTags = %v, want an error", tags)
	}
}
