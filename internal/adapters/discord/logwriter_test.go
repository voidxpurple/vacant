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

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

const logForum = "9900"

type logMessageCall struct {
	channelID string
	content   string
	flags     disgodiscord.MessageFlags
	allowed   map[string]any
}

type logPostCall struct {
	forumID string
	name    string
	intro   logMessageCall
}

type logMessageBody struct {
	Content         string                    `json:"content"`
	Flags           disgodiscord.MessageFlags `json:"flags"`
	AllowedMentions map[string]any            `json:"allowed_mentions"`
}

func (b logMessageBody) call(channelID string) logMessageCall {
	return logMessageCall{channelID: channelID, content: b.Content, flags: b.Flags, allowed: b.AllowedMentions}
}

type logServer struct {
	t       *testing.T
	mu      sync.Mutex
	sent    []logMessageCall
	posts   []logPostCall
	deleted []string
	fails   []*dmFailResponse
}

func (s *logServer) reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.t.Errorf("fake log server: %v", err)
	}
}

func (s *logServer) failNext(w http.ResponseWriter) bool {
	if len(s.fails) == 0 {
		return false
	}
	fail := s.fails[0]
	s.fails = s.fails[1:]
	if fail == nil {
		return false
	}
	if fail.retryAfter != "" {
		w.Header().Set("Retry-After", fail.retryAfter)
	}
	s.reply(w, fail.status, map[string]any{"message": fail.message, "code": fail.code})
	return true
}

func logMessageReply(channelID, content string) map[string]any {
	return map[string]any{
		"id": "5001", "channel_id": channelID, "type": 0, "content": content,
		"timestamp": "2026-12-22T12:00:00Z",
		"author":    map[string]any{"id": "2", "username": "vacant", "discriminator": "0"},
	}
}

func (s *logServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	channelID, action, found := strings.Cut(strings.TrimPrefix(r.URL.Path, "/channels/"), "/")
	switch {
	case !found:
		s.reply(w, http.StatusNotFound, map[string]any{"message": "not found", "code": 0})
	case r.Method == http.MethodPost && action == "threads":
		var body struct {
			Name    string         `json:"name"`
			Message logMessageBody `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			s.t.Errorf("decode create post body: %v", err)
		}
		if s.failNext(w) {
			return
		}
		threadID := fmt.Sprint(6001 + len(s.posts))
		s.posts = append(s.posts, logPostCall{forumID: channelID, name: body.Name, intro: body.Message.call(threadID)})
		s.reply(w, http.StatusCreated, map[string]any{
			"id": threadID, "type": 11, "guild_id": "1", "name": body.Name,
			"parent_id": channelID, "owner_id": "2",
			"message": logMessageReply(threadID, body.Message.Content),
		})
	case r.Method == http.MethodPost && action == "messages":
		var body logMessageBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			s.t.Errorf("decode create message body: %v", err)
		}
		if s.failNext(w) {
			return
		}
		if slices.Contains(s.deleted, channelID) {
			s.reply(w, http.StatusNotFound, map[string]any{"message": "Unknown Channel", "code": 10003})
			return
		}
		s.sent = append(s.sent, body.call(channelID))
		s.reply(w, http.StatusOK, logMessageReply(channelID, body.Content))
	default:
		s.reply(w, http.StatusNotFound, map[string]any{"message": "not found", "code": 0})
	}
}

func (s *logServer) messages() []logMessageCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.sent)
}

func (s *logServer) created() []logPostCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.posts)
}

func (s *logServer) delete(threadID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, threadID)
}

func (s *logServer) delivered() []string {
	var out []string
	for _, message := range s.messages() {
		out = append(out, message.channelID+" "+message.content)
	}
	return out
}

type logWriterHarness struct {
	writer  *discord.LogWriter
	restart func() *discord.LogWriter
	store   *testkit.FakeSetupRecords
	waits   *[]time.Duration
	logs    *strings.Builder
}

func logStore(t *testing.T, logForumID string) *testkit.FakeSetupRecords {
	t.Helper()
	store := testkit.NewFakeSetupRecords()
	record, err := app.NewSetupRecord("1", "1000", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	record.LogForumID = logForumID
	if err := store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	return store
}

func newLogWriterHarness(t *testing.T, server *logServer, logForumID string) logWriterHarness {
	t.Helper()
	server.t = t
	srv := testkit.NewServer(t, server)
	client := clientFor(srv.URL)
	store := logStore(t, logForumID)
	var waits []time.Duration
	wait := func(ctx context.Context, d time.Duration) error {
		waits = append(waits, d)
		return context.Cause(ctx)
	}
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	restart := func() *discord.LogWriter {
		writer, err := discord.NewLogWriter(store, store, client, client, wait, logger)
		if err != nil {
			t.Fatalf("NewLogWriter: %v", err)
		}
		return writer
	}
	return logWriterHarness{writer: restart(), restart: restart, store: store, waits: &waits, logs: &logs}
}

func logBatch(source string, entries ...string) app.ResultBatch {
	return app.ResultBatch{Source: source, Title: source, Intro: "Results of " + source, Entries: entries}
}

func TestLogWriterKeepsOnePostWhenOnlyItsTitleChanges(t *testing.T) {
	srv := &logServer{}
	h := newLogWriterHarness(t, srv, logForum)

	english := logBatch("notification-summary", "one")
	english.Title = "Daily summary"
	writeBatch(t, h.writer, english)
	portuguese := logBatch("notification-summary", "two")
	portuguese.Title = "Resumo"
	writeBatch(t, h.restart(), portuguese)

	if posts := srv.created(); len(posts) != 1 || posts[0].name != "Daily summary" {
		t.Fatalf("posts = %+v, want one post named by the first title", posts)
	}
	assertDelivered(t, srv, "6001 one", "6001 two")
	assertPostOf(t, h, "notification-summary", "6001")
}

func writeBatch(t *testing.T, writer *discord.LogWriter, batch app.ResultBatch) {
	t.Helper()
	if err := writer.WriteBatch(t.Context(), batch); err != nil {
		t.Fatalf("WriteBatch: %v", err)
	}
}

func assertSilent(t *testing.T, message logMessageCall) {
	t.Helper()
	wantFlags := disgodiscord.MessageFlagSuppressEmbeds | disgodiscord.MessageFlagSuppressNotifications
	if message.flags != wantFlags {
		t.Fatalf("flags = %d, want %d (SUPPRESS_EMBEDS | SUPPRESS_NOTIFICATIONS)", message.flags, wantFlags)
	}
	for _, key := range []string{"parse", "roles", "users"} {
		if list, ok := message.allowed[key].([]any); !ok || len(list) != 0 {
			t.Fatalf("allowed_mentions.%s = %v, want empty list", key, message.allowed[key])
		}
	}
}

func assertPostOf(t *testing.T, h logWriterHarness, source, want string) {
	t.Helper()
	got, found, err := h.store.LogPostThread(t.Context(), source)
	if err != nil || !found || got != want {
		t.Fatalf("recorded post of %s = %q found %v, %v; want %q", source, got, found, err, want)
	}
}

func assertDelivered(t *testing.T, server *logServer, want ...string) {
	t.Helper()
	if got := server.delivered(); !slices.Equal(got, want) {
		t.Fatalf("delivered = %v, want %v", got, want)
	}
}

func TestLogWriterOpensAPostForTheSourceAndCommentsEachResultInIt(t *testing.T) {
	srv := &logServer{}
	h := newLogWriterHarness(t, srv, logForum)

	writeBatch(t, h.writer, logBatch("lever", "Company: @everyone **Acme**", "entry-2"))

	posts := srv.created()
	if len(posts) != 1 || posts[0].forumID != logForum || posts[0].name != "lever" {
		t.Fatalf("posts = %+v, want one post named lever in the log forum", posts)
	}
	if posts[0].intro.content != "Results of lever" {
		t.Fatalf("intro = %q, want the intro of the batch", posts[0].intro.content)
	}
	assertDelivered(t, srv, "6001 Company: @everyone **Acme**", "6001 entry-2")
	assertSilent(t, posts[0].intro)
	for _, message := range srv.messages() {
		assertSilent(t, message)
	}
	assertPostOf(t, h, "lever", "6001")
}

func TestLogWriterUsesThePostOfEachSourceAgainAlsoAfterARestart(t *testing.T) {
	srv := &logServer{}
	h := newLogWriterHarness(t, srv, logForum)

	writeBatch(t, h.writer, logBatch("lever", "one"))
	writeBatch(t, h.writer, logBatch("himalayas", "two"))
	writeBatch(t, h.writer, logBatch("lever", "three"))
	writeBatch(t, h.restart(), logBatch("lever", "four"))

	if posts := srv.created(); len(posts) != 2 {
		t.Fatalf("posts = %+v, want one for each of the two sources", posts)
	}
	assertDelivered(t, srv, "6001 one", "6002 two", "6001 three", "6001 four")
}

func TestLogWriterCreatesADeletedPostAgain(t *testing.T) {
	srv := &logServer{}
	h := newLogWriterHarness(t, srv, logForum)
	writeBatch(t, h.writer, logBatch("lever", "one"))
	srv.delete("6001")

	writeBatch(t, h.writer, logBatch("lever", "two", "three"))

	if posts := srv.created(); len(posts) != 2 || posts[1].name != "lever" {
		t.Fatalf("posts = %+v, want the lever post created again", posts)
	}
	assertDelivered(t, srv, "6001 one", "6002 two", "6002 three")
	assertPostOf(t, h, "lever", "6002")
}

func TestLogWriterDoesNotKeepRecreatingAPostThatStaysMissing(t *testing.T) {
	srv := &logServer{deleted: []string{"6001"}}
	h := newLogWriterHarness(t, srv, logForum)

	writeBatch(t, h.writer, logBatch("lever", "one", "two"))

	if posts := srv.created(); len(posts) != 1 {
		t.Fatalf("posts = %+v, want a single attempt", posts)
	}
	assertDelivered(t, srv)
}

func TestLogWriterDoesNothingWhenNoLogForumIsRecorded(t *testing.T) {
	srv := &logServer{}
	h := newLogWriterHarness(t, srv, "")

	writeBatch(t, h.writer, logBatch("lever", "entry-1", "entry-2"))

	if posts, sent := srv.created(), srv.messages(); len(posts) != 0 || len(sent) != 0 {
		t.Fatalf("posts = %+v, sent = %+v, want nothing when no log forum is recorded", posts, sent)
	}
}

func TestLogWriterOpensNoPostForABatchWithNoEntry(t *testing.T) {
	srv := &logServer{}
	h := newLogWriterHarness(t, srv, logForum)

	writeBatch(t, h.writer, logBatch("lever"))
	writeBatch(t, h.writer, logBatch("lever", ""))

	if posts := srv.created(); len(posts) != 0 {
		t.Fatalf("posts = %+v, want none", posts)
	}
}

func TestLogWriterRetriesOn429AfterRetryAfter(t *testing.T) {
	limited := &dmFailResponse{
		status:     http.StatusTooManyRequests,
		message:    "You are being rate limited.",
		retryAfter: "2",
	}
	srv := &logServer{fails: []*dmFailResponse{limited, nil, limited}}
	h := newLogWriterHarness(t, srv, logForum)

	writeBatch(t, h.writer, logBatch("lever", "entry-1"))

	if !slices.Equal(*h.waits, []time.Duration{2 * time.Second, 2 * time.Second}) {
		t.Fatalf("waits = %v, want 2s for the post and 2s for the message", *h.waits)
	}
	if posts := srv.created(); len(posts) != 1 {
		t.Fatalf("posts = %+v, want one", posts)
	}
	assertDelivered(t, srv, "6001 entry-1")
}

func TestLogWriterDropsTheRestOfTheBatchOn403Or404AndLogsWarnWithoutEntryText(t *testing.T) {
	cases := map[string][]*dmFailResponse{
		"403 on the post":      {{status: http.StatusForbidden, code: 50001, message: "Missing Access"}},
		"403 on the message":   {nil, {status: http.StatusForbidden, code: 50001, message: "Missing Access"}},
		"404 on the message":   {nil, {status: http.StatusNotFound, code: 10008, message: "Unknown Message"}},
		"the forum is missing": {{status: http.StatusNotFound, code: 10003, message: "Unknown Channel"}},
	}
	for name, fails := range cases {
		t.Run(name, func(t *testing.T) {
			srv := &logServer{fails: slices.Clone(fails)}
			h := newLogWriterHarness(t, srv, logForum)

			writeBatch(t, h.writer, logBatch("lever", "secret-entry-1", "secret-entry-2"))

			assertDelivered(t, srv)
			code := fmt.Sprintf("code=%d", fails[len(fails)-1].code)
			logText := h.logs.String()
			if !strings.Contains(logText, "WARN") || !strings.Contains(logText, code) {
				t.Fatalf("logs = %q, want WARN with %s", logText, code)
			}
			if strings.Contains(logText, "secret-entry") {
				t.Fatalf("logs leaked entry text: %q", logText)
			}
		})
	}
}

func TestLogWriterDropsOnlyTheFailedMessageOnOtherErrors(t *testing.T) {
	broken := &dmFailResponse{status: http.StatusInternalServerError, message: "Internal Server Error"}
	for name, fails := range map[string][]*dmFailResponse{
		"on the post":    {broken},
		"on the message": {nil, broken},
	} {
		t.Run(name, func(t *testing.T) {
			srv := &logServer{fails: slices.Clone(fails)}
			h := newLogWriterHarness(t, srv, logForum)

			writeBatch(t, h.writer, logBatch("lever", "entry-1", "entry-2"))

			assertDelivered(t, srv, "6001 entry-2")
			if !strings.Contains(h.logs.String(), "WARN") {
				t.Fatalf("logs = %q, want WARN", h.logs.String())
			}
		})
	}
}

func TestLogWriterKeepsOnePostWhileItsThreadCannotBeRecorded(t *testing.T) {
	srv := &logServer{}
	h := newLogWriterHarness(t, srv, logForum)
	h.store.FailRecordLogPostWith(errors.New("disk full"))

	writeBatch(t, h.writer, logBatch("lever", "one", "two"))
	writeBatch(t, h.writer, logBatch("lever", "three"))
	h.store.FailRecordLogPostWith(nil)
	writeBatch(t, h.writer, logBatch("lever", "four"))
	writeBatch(t, h.restart(), logBatch("lever", "five"))

	if posts := srv.created(); len(posts) != 1 {
		t.Fatalf("posts = %+v, want one", posts)
	}
	assertDelivered(t, srv, "6001 one", "6001 two", "6001 three", "6001 four", "6001 five")
	if !strings.Contains(h.logs.String(), "disk full") {
		t.Fatalf("logs = %q, want the failure to record", h.logs.String())
	}
}

type unreadablePosts struct {
	app.LogPostStore
}

func (unreadablePosts) LogPostThread(context.Context, string) (string, bool, error) {
	return "", false, errors.New("db unavailable")
}

func TestLogWriterOpensNoPostWhenItCannotReadTheRecordedOne(t *testing.T) {
	srv := &logServer{t: t}
	client := clientFor(testkit.NewServer(t, srv).URL)
	store := logStore(t, logForum)
	var logs strings.Builder
	writer, err := discord.NewLogWriter(store, unreadablePosts{store}, client, client,
		func(context.Context, time.Duration) error { return nil }, slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatalf("NewLogWriter: %v", err)
	}

	writeBatch(t, writer, logBatch("lever", "entry-1"))

	if posts := srv.created(); len(posts) != 0 {
		t.Fatalf("posts = %+v, want none", posts)
	}
	if !strings.Contains(logs.String(), "db unavailable") {
		t.Fatalf("logs = %q, want the read failure", logs.String())
	}
}

func TestNewLogWriterValidatesArguments(t *testing.T) {
	store := testkit.NewFakeSetupRecords()
	client := clientFor("http://127.0.0.1:0")
	wait := func(context.Context, time.Duration) error { return nil }
	for name, build := range map[string]func() (*discord.LogWriter, error){
		"setup":    func() (*discord.LogWriter, error) { return discord.NewLogWriter(nil, store, client, client, wait, nil) },
		"posts":    func() (*discord.LogWriter, error) { return discord.NewLogWriter(store, nil, client, client, wait, nil) },
		"channels": func() (*discord.LogWriter, error) { return discord.NewLogWriter(store, store, nil, client, wait, nil) },
		"threads":  func() (*discord.LogWriter, error) { return discord.NewLogWriter(store, store, client, nil, wait, nil) },
		"wait": func() (*discord.LogWriter, error) {
			return discord.NewLogWriter(store, store, client, client, nil, nil)
		},
	} {
		if writer, err := build(); err == nil || writer != nil {
			t.Fatalf("NewLogWriter without %s = %v, %v; want error", name, writer, err)
		}
	}
}
