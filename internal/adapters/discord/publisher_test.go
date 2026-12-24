package discord_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	disgodiscord "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

const (
	forumID  = snowflake.ID(1000)
	threadID = "4242"
)

type noRateLimiter struct{}

func (noRateLimiter) MaxRetries() int                                    { return 0 }
func (noRateLimiter) Close(context.Context)                              {}
func (noRateLimiter) Reset()                                             {}
func (noRateLimiter) Wait(context.Context, *rest.CompiledEndpoint) error { return nil }
func (noRateLimiter) Unlock(*rest.CompiledEndpoint, *http.Response) error {
	return nil
}

type forumServer struct {
	t          *testing.T
	mu         sync.Mutex
	tags       map[string]string
	limited    int
	requests   int
	failWith   int
	retryAfter string
	created    []map[string]any
}

func (f *forumServer) check(err error) {
	if err != nil {
		f.t.Errorf("fake forum server: %v", err)
	}
}

func (f *forumServer) reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	f.check(json.NewEncoder(w).Encode(body))
}

func (f *forumServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests++
	if f.limited > 0 {
		f.limited--
		if f.retryAfter != "" {
			w.Header().Set("Retry-After", f.retryAfter)
		}
		f.reply(w, http.StatusTooManyRequests,
			map[string]any{"message": "You are being rate limited.", "retry_after": 1, "global": false})
		return
	}
	if f.failWith != 0 {
		f.reply(w, f.failWith, map[string]any{"message": "boom", "code": 0})
		return
	}
	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, fmt.Sprintf("/channels/%d", forumID)):
		tags := make([]map[string]any, 0, len(f.tags))
		for name, id := range f.tags {
			tags = append(tags, map[string]any{"id": id, "name": name, "moderated": false})
		}
		f.reply(w, http.StatusOK, map[string]any{
			"id": fmt.Sprint(forumID), "type": 15, "guild_id": "1", "name": "jobs",
			"available_tags": tags,
		})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, fmt.Sprintf("/channels/%d/threads", forumID)):
		var body map[string]any
		f.check(json.NewDecoder(r.Body).Decode(&body))
		f.created = append(f.created, body)
		f.reply(w, http.StatusOK, map[string]any{
			"id": threadID, "type": 11, "guild_id": "1", "name": body["name"],
			"parent_id": fmt.Sprint(forumID), "owner_id": "2",
			"message": map[string]any{
				"id": threadID, "channel_id": threadID, "type": 0,
				"content": "", "timestamp": "2026-12-01T12:00:00Z",
				"author": map[string]any{"id": "2", "username": "vacant", "discriminator": "0"},
			},
		})
	default:
		f.reply(w, http.StatusNotFound, map[string]any{"message": "not found", "code": 0})
	}
}

func (f *forumServer) createdPosts() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.created)
}

func (f *forumServer) requestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests
}

type waits struct {
	durations []time.Duration
	err       error
}

func (w *waits) wait(_ context.Context, d time.Duration) error {
	w.durations = append(w.durations, d)
	return w.err
}

type publisherHarness struct {
	publisher *discord.ForumPublisher
	server    *forumServer
	waits     *waits
}

func standardTags() map[string]string {
	return map[string]string{"backend": "11", "remote": "12", "employee": "13", "contractor": "14"}
}

func forumPost() app.Post {
	return app.Post{
		Title: "[senior] backend · Java — Acme",
		Body:  "Company: Acme\nSummary: Build the API.",
		Tags:  []string{"backend", "remote", "employee"},
	}
}

func clientFor(url string) rest.Rest {
	return rest.New(rest.NewClient("token",
		rest.WithURL(url),
		rest.WithRateLimiter(noRateLimiter{}),
	))
}

func defaultRetry() discord.RetryPolicy {
	return discord.RetryPolicy{MaxAttempts: 3, Backoff: 500 * time.Millisecond}
}

func newPublisherHarness(t *testing.T, server *forumServer, retry discord.RetryPolicy) *publisherHarness {
	t.Helper()
	return newPublisherHarnessLoggingTo(t, server, retry, slog.New(slog.DiscardHandler))
}

func newPublisherHarnessLoggingTo(
	t *testing.T, server *forumServer, retry discord.RetryPolicy, log *slog.Logger,
) *publisherHarness {
	t.Helper()
	server.t = t
	srv := testkit.NewServer(t, server)
	client := clientFor(srv.URL)
	w := &waits{}
	publisher, err := discord.NewForumPublisher(setupStore(t, app.LocaleEnglish), client, client, retry, w.wait, log)
	if err != nil {
		t.Fatalf("NewForumPublisher: %v", err)
	}
	return &publisherHarness{publisher: publisher, server: server, waits: w}
}

func appliedTags(t *testing.T, body map[string]any) []string {
	t.Helper()
	raw, ok := body["applied_tags"].([]any)
	if !ok {
		t.Fatalf("applied_tags = %v, want a list", body["applied_tags"])
	}
	tags := make([]string, len(raw))
	for i, v := range raw {
		tags[i] = fmt.Sprint(v)
	}
	slices.Sort(tags)
	return tags
}

func allowedMentions(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	message, ok := body["message"].(map[string]any)
	if !ok {
		t.Fatalf("message = %v, want an object", body["message"])
	}
	allowed, ok := message["allowed_mentions"].(map[string]any)
	if !ok {
		t.Fatalf("allowed_mentions = %v, want an object", message["allowed_mentions"])
	}
	return allowed
}

func layoutPostText(t *testing.T, message map[string]any) string {
	t.Helper()
	for _, field := range []string{"content", "embeds"} {
		if value, found := message[field]; found {
			t.Fatalf("%s = %v, want none in a Components V2 message", field, value)
		}
	}
	want := disgodiscord.MessageFlagIsComponentsV2 | disgodiscord.MessageFlagSuppressEmbeds
	if message["flags"] != float64(want) {
		t.Fatalf("flags = %v, want %d: Components V2 and no link preview", message["flags"], want)
	}
	components, ok := message["components"].([]any)
	if !ok || len(components) != 1 {
		t.Fatalf("components = %v, want one", message["components"])
	}
	display, ok := components[0].(map[string]any)
	if !ok || display["type"] != float64(disgodiscord.ComponentTypeTextDisplay) {
		t.Fatalf("component = %v, want a Text Display", components[0])
	}
	text, ok := display["content"].(string)
	if !ok {
		t.Fatalf("component = %v, want a text", display)
	}
	return text
}

func TestForumPublisherAllowsNobody(t *testing.T) {
	h := newPublishHarnessWithTags(t)

	got, err := h.publisher.Publish(t.Context(), forumPost())
	if err != nil || got != threadID {
		t.Fatalf("Publish = %q, %v, want thread %q", got, err, threadID)
	}

	allowed := allowedMentions(t, h.server.createdPosts()[0])
	for _, key := range []string{"parse", "roles", "users"} {
		if list, ok := allowed[key].([]any); !ok || len(list) != 0 {
			t.Fatalf("%s = %v, want an empty list", key, allowed[key])
		}
	}
}

func TestForumPublisherNeverPingsMentionsInPostBody(t *testing.T) {
	h := newPublishHarnessWithTags(t)
	post := forumPost()
	post.Body = "Summary: @everyone @here <@777> <@&555>"

	got, err := h.publisher.Publish(t.Context(), post)
	if err != nil || got != threadID {
		t.Fatalf("Publish = %q, %v, want thread %q", got, err, threadID)
	}

	allowed := allowedMentions(t, h.server.createdPosts()[0])
	for _, key := range []string{"parse", "roles", "users"} {
		if list, ok := allowed[key].([]any); !ok || len(list) != 0 {
			t.Fatalf("%s = %v, want an empty list", key, allowed[key])
		}
	}
}

func newPublishHarnessWithTags(t *testing.T) *publisherHarness {
	t.Helper()
	return newPublisherHarness(t, &forumServer{tags: standardTags()}, defaultRetry())
}

func TestForumPublisherCreatesOneThreadWithTheAppliedTags(t *testing.T) {
	h := newPublisherHarness(t, &forumServer{tags: standardTags()}, defaultRetry())
	post := forumPost()

	got, err := h.publisher.Publish(t.Context(), post)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}

	if got != threadID {
		t.Fatalf("thread id = %q, want %q", got, threadID)
	}
	created := h.server.createdPosts()
	if len(created) != 1 {
		t.Fatalf("created %d threads, want 1", len(created))
	}
	if created[0]["name"] != post.Title {
		t.Fatalf("title = %v, want %q", created[0]["name"], post.Title)
	}
	message, ok := created[0]["message"].(map[string]any)
	if !ok {
		t.Fatalf("message = %v, want an object", created[0]["message"])
	}
	if text := layoutPostText(t, message); text != post.Body {
		t.Fatalf("body = %q, want %q", text, post.Body)
	}
	want := []string{"11", "12", "13"}
	if applied := appliedTags(t, created[0]); !slices.Equal(applied, want) {
		t.Fatalf("applied tags = %v, want %v", applied, want)
	}
}

func TestForumPublisherWaitsAndRetriesAfterARateLimit(t *testing.T) {
	server := &forumServer{tags: standardTags(), limited: 2, retryAfter: "3"}
	h := newPublisherHarness(t, server, defaultRetry())

	got, err := h.publisher.Publish(t.Context(), forumPost())
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}

	if got != threadID {
		t.Fatalf("thread id = %q, want %q", got, threadID)
	}
	want := []time.Duration{3 * time.Second, 3 * time.Second}
	if !slices.Equal(h.waits.durations, want) {
		t.Fatalf("waits = %v, want %v", h.waits.durations, want)
	}
	if n := len(h.server.createdPosts()); n != 1 {
		t.Fatalf("created %d threads, want 1", n)
	}
}

func TestForumPublisherBacksOffWhenTheRateLimitHasNoRetryAfter(t *testing.T) {
	server := &forumServer{tags: standardTags(), limited: 2}
	h := newPublisherHarness(t, server, defaultRetry())

	got, err := h.publisher.Publish(t.Context(), forumPost())
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}

	if got != threadID {
		t.Fatalf("thread id = %q, want %q", got, threadID)
	}
	want := []time.Duration{500 * time.Millisecond, time.Second}
	if !slices.Equal(h.waits.durations, want) {
		t.Fatalf("waits = %v, want %v", h.waits.durations, want)
	}
}

func TestForumPublisherGivesUpAfterTheBoundedAttempts(t *testing.T) {
	server := &forumServer{tags: standardTags(), limited: 100, retryAfter: "1"}
	h := newPublisherHarness(t, server, discord.RetryPolicy{MaxAttempts: 3, Backoff: time.Second})

	got, err := h.publisher.Publish(t.Context(), forumPost())

	if !errors.Is(err, discord.ErrRateLimited) {
		t.Fatalf("error = %v, want ErrRateLimited", err)
	}
	if got != "" {
		t.Fatalf("thread id = %q, want none", got)
	}
	if len(h.waits.durations) != 2 {
		t.Fatalf("waited %d times, want 2 (3 attempts)", len(h.waits.durations))
	}
	if n := server.requestCount(); n != 3 {
		t.Fatalf("server saw %d requests, want 3", n)
	}
	if n := len(h.server.createdPosts()); n != 0 {
		t.Fatalf("created %d threads, want 0", n)
	}
}

func TestForumPublisherStopsWaitingWhenTheContextEnds(t *testing.T) {
	server := &forumServer{tags: standardTags(), limited: 5, retryAfter: "1"}
	h := newPublisherHarness(t, server, defaultRetry())
	h.waits.err = context.Canceled

	got, err := h.publisher.Publish(t.Context(), forumPost())

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if got != "" {
		t.Fatalf("thread id = %q, want none", got)
	}
	if len(h.waits.durations) != 1 {
		t.Fatalf("waited %d times, want 1", len(h.waits.durations))
	}
}

func TestForumPublisherPostsWithoutAnAreaTagTheForumLacksAndWarnsWithItsName(t *testing.T) {
	tags := standardTags()
	delete(tags, "backend")
	logs := &syncBuffer{}
	h := newPublisherHarnessLoggingTo(t, &forumServer{tags: tags}, defaultRetry(),
		slog.New(slog.NewTextHandler(logs, nil)))
	post := forumPost()
	post.AreaTag = "backend"

	got, err := h.publisher.Publish(t.Context(), post)
	if err != nil || got != threadID {
		t.Fatalf("Publish = %q, %v, want thread %q", got, err, threadID)
	}

	if applied := appliedTags(t, h.server.createdPosts()[0]); !slices.Equal(applied, []string{"12", "13"}) {
		t.Fatalf("applied_tags = %v, want only the work model and contract tags", applied)
	}
	if out := logs.String(); !strings.Contains(out, "level=WARN") || !strings.Contains(out, "tag=backend") {
		t.Fatalf("logs = %q, want a warning naming the tag", out)
	}
}

func TestForumPublisherStillRejectsAnUnknownTagThatIsNotTheAreaTag(t *testing.T) {
	tags := standardTags()
	delete(tags, "remote")
	h := newPublisherHarness(t, &forumServer{tags: tags}, defaultRetry())
	post := forumPost()
	post.AreaTag = "backend"

	got, err := h.publisher.Publish(t.Context(), post)

	if !errors.Is(err, discord.ErrUnknownTag) || got != "" || len(h.server.createdPosts()) != 0 {
		t.Fatalf("Publish = %q, %v; want ErrUnknownTag and no thread", got, err)
	}
}

func portugueseTagNames(t *testing.T) app.TagNames {
	t.Helper()
	names, err := app.NewTagNames(testkit.PrefixedTagMessages("pt-"))
	if err != nil {
		t.Fatalf("NewTagNames: %v", err)
	}
	return names
}

func fullPortugueseForumWithoutTheAITag(t *testing.T) *tagServer {
	t.Helper()
	records := []tagRecord{{ID: "1", Name: "legacy"}}
	for i, name := range portugueseTagNames(t).All() {
		if name != "pt-"+testkit.TagName("ai") {
			records = append(records, tagRecord{ID: fmt.Sprint(10 + i), Name: name})
		}
	}
	return newTagServer(records...)
}

func failSetupInEnglish(t *testing.T, store app.SetupStore, forum app.TagForum) {
	t.Helper()
	opener := testkit.NewFakeForumOpener()
	opener.Add(fmt.Sprint(forumID), testkit.NewFakeForumInspector(), forum)
	setup, err := app.NewSetupForum(store, opener, testkit.NewFakeForumCreator(opener, "77"), map[string]app.Messages{
		app.LocaleEnglish:    testkit.TagMessages(),
		app.LocalePortuguese: testkit.PrefixedTagMessages("pt-"),
	}, testkit.TagEmoji(t))
	if err != nil {
		t.Fatalf("NewSetupForum: %v", err)
	}
	report, err := setup.Run(t.Context(), app.SetupRequest{GuildID: "1", Locale: app.LocaleEnglish})
	if !errors.Is(err, app.ErrTooManyTags) {
		t.Fatalf("Run = %+v, %v; want ErrTooManyTags", report, err)
	}
}

func TestForumPublisherStillPublishesInTheRecordedLocaleAfterAFailedSetup(t *testing.T) {
	store := setupStore(t, app.LocalePortuguese)
	setupServer := fullPortugueseForumWithoutTheAITag(t)
	failSetupInEnglish(t, store, newForumTags(t, setupServer))
	tags := map[string]string{}
	for _, tag := range setupServer.snapshot() {
		tags[tag.Name] = tag.ID
	}
	server := &forumServer{t: t, tags: tags}
	client := clientFor(testkit.NewServer(t, server).URL)
	publisher, err := discord.NewForumPublisher(store, client, client, defaultRetry(), (&waits{}).wait,
		slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewForumPublisher: %v", err)
	}
	names := portugueseTagNames(t)
	job := testkit.ContractJob(t, "Backend Developer", "https://jobs.example/1")
	post := app.Post{Title: "t", Body: "b", Tags: names.Of(job), AreaTag: names.OfArea(job.Area())}

	got, err := publisher.Publish(t.Context(), post)
	if err != nil || got != threadID {
		t.Fatalf("Publish = %q, %v, want thread %q", got, err, threadID)
	}

	want := make([]string, len(post.Tags))
	for i, name := range post.Tags {
		want[i] = tags[name]
	}
	slices.Sort(want)
	if applied := appliedTags(t, server.createdPosts()[0]); len(want) != 3 || !slices.Equal(applied, want) {
		t.Fatalf("applied tags = %v, want %v", applied, want)
	}
}

func TestForumPublisherRejectsAnUnknownTagAndCreatesNothing(t *testing.T) {
	tags := standardTags()
	delete(tags, "remote")
	h := newPublisherHarness(t, &forumServer{tags: tags}, defaultRetry())

	got, err := h.publisher.Publish(t.Context(), forumPost())

	var unknown *discord.UnknownTagError
	if !errors.As(err, &unknown) {
		t.Fatalf("error = %v, want an UnknownTagError", err)
	}
	if unknown.Tag != "remote" || unknown.Forum != forumID {
		t.Fatalf("error names tag %q of forum %s, want %q of forum %s",
			unknown.Tag, unknown.Forum, "remote", forumID)
	}
	if !errors.Is(err, discord.ErrUnknownTag) {
		t.Fatalf("error = %v, want ErrUnknownTag", err)
	}
	if got != "" {
		t.Fatalf("thread id = %q, want none", got)
	}
	if n := len(h.server.createdPosts()); n != 0 {
		t.Fatalf("created %d threads, want 0", n)
	}
}

func TestForumPublisherDoesNotRetryAnotherFailure(t *testing.T) {
	server := &forumServer{tags: standardTags(), failWith: http.StatusInternalServerError}
	h := newPublisherHarness(t, server, defaultRetry())

	got, err := h.publisher.Publish(t.Context(), forumPost())

	if err == nil || errors.Is(err, discord.ErrRateLimited) {
		t.Fatalf("error = %v, want a failure that is not a rate limit", err)
	}
	if got != "" {
		t.Fatalf("thread id = %q, want none", got)
	}
	if len(h.waits.durations) != 0 {
		t.Fatalf("waited %d times, want 0", len(h.waits.durations))
	}
	if n := server.requestCount(); n != 1 {
		t.Fatalf("server saw %d requests, want 1", n)
	}
}

func TestForumPublisherFailsWhenTheChannelIsNotAForum(t *testing.T) {
	srv := testkit.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		err := json.NewEncoder(w).Encode(map[string]any{
			"id": fmt.Sprint(forumID), "type": 0, "guild_id": "1", "name": "general",
		})
		if err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	client := clientFor(srv.URL)
	publisher, err := discord.NewForumPublisher(setupStore(t, app.LocaleEnglish), client, client, defaultRetry(), (&waits{}).wait, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewForumPublisher: %v", err)
	}

	got, err := publisher.Publish(t.Context(), forumPost())

	if !errors.Is(err, discord.ErrNotAForum) {
		t.Fatalf("error = %v, want ErrNotAForum", err)
	}
	if got != "" {
		t.Fatalf("thread id = %q, want none", got)
	}
}

func TestForumPublisherPublishesToTheForumOfTheRecordRead(t *testing.T) {
	server := &forumServer{tags: standardTags()}
	h := newPublisherHarness(t, server, defaultRetry())

	if id, err := h.publisher.Publish(t.Context(), forumPost()); err != nil || id != threadID {
		t.Fatalf("Publish: %v", err)
	}
	if got := server.createdPosts(); len(got) != 1 {
		t.Fatalf("posts created in forum %d = %d, want 1", forumID, len(got))
	}
}

func TestForumPublisherRefusesToPublishBeforeTheSetup(t *testing.T) {
	server := &forumServer{t: t, tags: standardTags()}
	srv := testkit.NewServer(t, server)
	client := clientFor(srv.URL)
	publisher, err := discord.NewForumPublisher(setupStore(t, ""), client, client, defaultRetry(), (&waits{}).wait, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewForumPublisher: %v", err)
	}

	got, err := publisher.Publish(t.Context(), forumPost())

	if !errors.Is(err, discord.ErrNotSetUp) || got != "" {
		t.Fatalf("Publish = %q, %v; want ErrNotSetUp", got, err)
	}
	if n := server.requestCount(); n != 0 {
		t.Fatalf("server saw %d requests, want 0", n)
	}
}

func TestForumPublisherReportsAFailureToReadTheRecord(t *testing.T) {
	store := setupStore(t, app.LocaleEnglish)
	store.FailWith(errBoom)
	client := clientFor("http://127.0.0.1:1")
	publisher, err := discord.NewForumPublisher(store, client, client, defaultRetry(), (&waits{}).wait, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewForumPublisher: %v", err)
	}

	if id, err := publisher.Publish(t.Context(), forumPost()); !errors.Is(err, errBoom) || id != "" {
		t.Fatalf("Publish error = %v, want the store failure", err)
	}
}

func TestForumPublisherRefusesAForumIdThatIsNotAnId(t *testing.T) {
	store := testkit.NewFakeSetupRecords()
	record, err := app.NewSetupRecord("1", "forum", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	client := clientFor("http://127.0.0.1:1")
	publisher, err := discord.NewForumPublisher(store, client, client, defaultRetry(), (&waits{}).wait, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewForumPublisher: %v", err)
	}

	if got, err := publisher.Publish(t.Context(), forumPost()); err == nil || got != "" {
		t.Fatalf("Publish = %q, %v; want an error", got, err)
	}
}

func TestNewForumPublisherRejectsAnInvalidSetup(t *testing.T) {
	client := clientFor("http://127.0.0.1:1")
	wait := (&waits{}).wait
	store := setupStore(t, app.LocaleEnglish)
	cases := map[string]struct {
		setup    app.SetupReader
		channels rest.Channels
		threads  rest.Threads
		retry    discord.RetryPolicy
		wait     discord.Wait
	}{
		"no setup reader":    {nil, client, client, defaultRetry(), wait},
		"no channels client": {store, nil, client, defaultRetry(), wait},
		"no threads client":  {store, client, nil, defaultRetry(), wait},
		"no attempts":        {store, client, client, discord.RetryPolicy{MaxAttempts: 0, Backoff: time.Second}, wait},
		"no backoff":         {store, client, client, discord.RetryPolicy{MaxAttempts: 3, Backoff: 0}, wait},
		"no wait function":   {store, client, client, defaultRetry(), nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			publisher, err := discord.NewForumPublisher(
				tc.setup, tc.channels, tc.threads, tc.retry, tc.wait, slog.New(slog.DiscardHandler))
			if err == nil {
				t.Fatalf("NewForumPublisher = %v, want an error", publisher)
			}
		})
	}
	t.Run("no logger", func(t *testing.T) {
		publisher, err := discord.NewForumPublisher(store, client, client, defaultRetry(), wait, nil)
		if err == nil {
			t.Fatalf("NewForumPublisher = %v, want an error", publisher)
		}
	})
}

func TestSleepReturnsAtOnceForNoDelayAndStopsOnCancel(t *testing.T) {
	if err := discord.Sleep(t.Context(), 0); err != nil {
		t.Fatalf("Sleep: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := discord.Sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("Sleep on a canceled context = %v, want context.Canceled", err)
	}
}
