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
	EmojiID   string `json:"emoji_id,omitempty"`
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

func (s *tagServer) snapshot() []tagRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.tags)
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

func syncTagsFor(t *testing.T, forum app.TagForum) *app.SyncTags {
	t.Helper()
	names, err := app.NewTagNames(testkit.TagMessages())
	if err != nil {
		t.Fatalf("NewTagNames: %v", err)
	}
	return app.NewSyncTags(forum, names, testkit.TagEmoji(t))
}

func TestForumTagsListsTheNamesOfTheForum(t *testing.T) {
	server := newTagServer(tagRecord{ID: "11", Name: "backend"}, tagRecord{ID: "12", Name: "remote"})
	tags := newForumTags(t, server)

	got, err := tags.Tags(t.Context())
	if err != nil {
		t.Fatalf("Tags: %v", err)
	}

	if want := []app.ForumTag{{Name: "backend"}, {Name: "remote"}}; !slices.Equal(got, want) {
		t.Fatalf("Tags = %v, want %v", got, want)
	}
}

func TestForumTagsReadBothEmojiFields(t *testing.T) {
	server := newTagServer(
		tagRecord{ID: "11", Name: "standard", EmojiName: "\U0001F9EA"},
		tagRecord{ID: "12", Name: "custom", EmojiID: "777"},
		tagRecord{ID: "13", Name: "none"},
	)
	tags := newForumTags(t, server)

	got, err := tags.Tags(t.Context())
	if err != nil {
		t.Fatalf("Tags: %v", err)
	}

	want := []app.ForumTag{
		{Name: "standard", Emoji: "\U0001F9EA", HasEmoji: true},
		{Name: "custom", HasEmoji: true},
		{Name: "none"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Tags = %v, want %v", got, want)
	}
}

func TestForumTagsAddSendsTheStandardEmojiAndNoCustomOne(t *testing.T) {
	server := newTagServer()
	tags := newForumTags(t, server)

	if err := tags.AddTags(t.Context(), []app.ForumTag{{Name: "backend", Emoji: "\U0001F529"}}); err != nil {
		t.Fatalf("AddTags: %v", err)
	}

	sent := server.lastPatch()
	if len(sent) != 1 || sent[0].EmojiName != "\U0001F529" || sent[0].EmojiID != "" {
		t.Fatalf("sent %+v, want emoji_name U+1F529 and no emoji_id", sent)
	}
}

func TestForumTagsSetEmojiFillsOnlyTheTagsWithNoEmoji(t *testing.T) {
	server := newTagServer(
		tagRecord{ID: "11", Name: "backend"},
		tagRecord{ID: "12", Name: "remote", EmojiName: "\U0001F9EA"},
		tagRecord{ID: "13", Name: "employee", EmojiID: "777"},
		tagRecord{ID: "14", Name: "legacy"},
	)
	tags := newForumTags(t, server)
	wanted := []app.ForumTag{
		{Name: "backend", Emoji: "\U0001F529"},
		{Name: "remote", Emoji: "\U0001F3E0"},
		{Name: "employee", Emoji: "\U0001F4BC"},
	}

	if err := tags.SetEmoji(t.Context(), wanted); err != nil {
		t.Fatalf("SetEmoji: %v", err)
	}

	want := []tagRecord{
		{ID: "11", Name: "backend", EmojiName: "\U0001F529"},
		{ID: "12", Name: "remote", EmojiName: "\U0001F9EA"},
		{ID: "13", Name: "employee", EmojiID: "777"},
		{ID: "14", Name: "legacy"},
	}
	if got := server.lastPatch(); !slices.Equal(got, want) {
		t.Fatalf("sent %+v, want %+v", got, want)
	}
}

func TestForumTagsSetEmojiSendsNothingWhenNoTagNeedsOne(t *testing.T) {
	server := newTagServer(tagRecord{ID: "11", Name: "backend", EmojiName: "\U0001F9EA"})
	tags := newForumTags(t, server)

	if err := tags.SetEmoji(t.Context(), []app.ForumTag{{Name: "backend", Emoji: "\U0001F529"}}); err != nil {
		t.Fatalf("SetEmoji: %v", err)
	}

	if server.patchCount() != 0 {
		t.Fatal("the forum was updated although no tag needed an emoji")
	}
}

func TestSetupOnTheDiscordForumGivesTheEmojiToTagsWithNoneAndThenChangesNothing(t *testing.T) {
	server := newTagServer(tagRecord{ID: "11", Name: "T-backend"})
	useCase := syncTagsFor(t, newForumTags(t, server))

	first, err := useCase.Run(t.Context())
	if err != nil || len(first.Created) != 19 {
		t.Fatalf("first Run = %+v, %v; want 19 created tags", first, err)
	}
	patches := server.patchCount()
	second, err := useCase.Run(t.Context())
	if err != nil || len(second.Created) != 0 {
		t.Fatalf("second Run = %+v, %v; want nothing created", second, err)
	}

	if server.patchCount() != patches {
		t.Fatalf("the second run updated the forum %d more times", server.patchCount()-patches)
	}
	for _, tag := range server.snapshot() {
		if tag.EmojiName == "" {
			t.Fatalf("tag %q has no emoji", tag.Name)
		}
	}
}

func TestForumTagsAddKeepsTheExistingTagsWithTheirIdentity(t *testing.T) {
	existing := tagRecord{ID: "11", Name: "legacy", Moderated: true, EmojiName: "x"}
	server := newTagServer(existing, tagRecord{ID: "12", Name: "backend"})
	tags := newForumTags(t, server)

	if err := tags.AddTags(t.Context(), []app.ForumTag{{Name: "remote"}, {Name: "employee"}}); err != nil {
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
	if got, want := server.names(), []string{"legacy", "backend", "remote", "employee"}; !slices.Equal(got, want) {
		t.Fatalf("forum tags = %v, want %v", got, want)
	}
}

func TestForumTagsRenameKeepsTheIdAndTheEmoji(t *testing.T) {
	server := newTagServer(
		tagRecord{ID: "11", Name: "vagas", Moderated: true, EmojiName: "x"},
		tagRecord{ID: "12", Name: "other", EmojiID: "5"},
	)
	tags := newForumTags(t, server)

	if err := tags.RenameTags(t.Context(), []app.TagRename{{From: "vagas", To: "jobs"}}); err != nil {
		t.Fatalf("RenameTags: %v", err)
	}

	want := []tagRecord{
		{ID: "11", Name: "jobs", Moderated: true, EmojiName: "x"},
		{ID: "12", Name: "other", EmojiID: "5"},
	}
	if got := server.snapshot(); !slices.Equal(got, want) {
		t.Fatalf("forum tags = %+v, want %+v", got, want)
	}
}

func TestForumTagsRenameSendsNothingWhenNoTagMatches(t *testing.T) {
	server := newTagServer(tagRecord{ID: "11", Name: "other"})
	tags := newForumTags(t, server)

	if err := tags.RenameTags(t.Context(), []app.TagRename{{From: "vagas", To: "jobs"}}); err != nil {
		t.Fatalf("RenameTags: %v", err)
	}

	if server.patchCount() != 0 {
		t.Fatalf("patches = %d, want 0", server.patchCount())
	}
}

func TestSyncTagsOnTheDiscordForumLeavesTwentyTagsAfterTwoRuns(t *testing.T) {
	server := newTagServer()
	useCase := syncTagsFor(t, newForumTags(t, server))

	first, err := useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("first Run: %v", err)
	}
	second, err := useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if got := server.names(); len(got) != 20 {
		t.Fatalf("forum has %d tags, want 20: %v", len(got), got)
	}
	if len(first.Created) != 20 || len(second.Created) != 0 {
		t.Fatalf("created %d then %d tags, want 20 then 0", len(first.Created), len(second.Created))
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
	addErr := tags.AddTags(t.Context(), []app.ForumTag{{Name: "backend"}})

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
	addErr := tags.AddTags(t.Context(), []app.ForumTag{{Name: "backend"}})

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

	err := tags.AddTags(t.Context(), []app.ForumTag{{Name: "backend"}})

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
