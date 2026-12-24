package discord_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"

	disgodiscord "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

const goneThreadID = "5555"

type goneRequest struct {
	method string
	path   string
	body   map[string]any
}

type goneServer struct {
	t          *testing.T
	mu         sync.Mutex
	requests   []goneRequest
	statusFor  map[string][]int
	retryAfter string
	code       int
}

func (g *goneServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	var body map[string]any
	if r.Body != nil && r.Method != http.MethodDelete {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			g.t.Errorf("fake gone server: decode body: %v", err)
		}
	}
	call := goneRequest{method: r.Method, path: r.URL.Path, body: body}
	g.requests = append(g.requests, call)
	key := g.stepOf(call)
	if statuses := g.statusFor[key]; len(statuses) > 0 {
		status := statuses[0]
		g.statusFor[key] = statuses[1:]
		if status == http.StatusTooManyRequests && g.retryAfter != "" {
			w.Header().Set("Retry-After", g.retryAfter)
		}
		g.reply(w, status, map[string]any{"message": "refused", "code": g.code})
		return
	}
	switch {
	case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/messages/"+goneThreadID):
		g.reply(w, http.StatusOK, map[string]any{
			"id": goneThreadID, "channel_id": goneThreadID, "type": 0, "content": "",
			"timestamp": "2026-12-01T12:00:00Z",
			"author":    map[string]any{"id": "2", "username": "vacant", "discriminator": "0"},
		})
	default:
		g.reply(w, http.StatusOK, map[string]any{
			"id": goneThreadID, "type": 11, "guild_id": "1", "name": "thread",
			"parent_id": fmt.Sprint(forumID), "owner_id": "2",
		})
	}
}

func (g *goneServer) stepOf(call goneRequest) string {
	switch {
	case call.method == http.MethodDelete:
		return "delete"
	case strings.Contains(call.path, "/messages/"):
		return "body"
	case call.body["archived"] != nil:
		return "lock"
	default:
		return "title"
	}
}

func (g *goneServer) reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		g.t.Errorf("fake gone server: %v", err)
	}
}

func (g *goneServer) calls() []goneRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.requests)
}

type goneHarness struct {
	poster *discord.GonePoster
	server *goneServer
	waits  *waits
}

func goneMessages() app.Messages {
	messages := app.Messages{
		app.MessageRole:                   "Role",
		app.MessageCompany:                "Company",
		app.MessageLevel:                  "Level",
		app.MessageArea:                   "Area",
		app.MessageContract:               "Contract",
		app.MessageWorkModel:              "Work model",
		app.MessageSalary:                 "Salary",
		app.MessageLocation:               "Location",
		app.MessageLanguage:               "Posting language",
		app.MessageStack:                  "Stack",
		app.MessagePublished:              "Published",
		app.MessageApplyLink:              "Apply link",
		app.MessageSource:                 "Source",
		app.MessageSummary:                "Summary",
		app.MessageLanguageWarning:        "Warning: {languages}",
		app.MessageAbroadWarning:          "Outside Brazil: confirm visa or relocation.",
		app.MessageTitleWorldwide:         "Worldwide",
		app.MessagePostUnknown:            "Not informed",
		app.MessageSalaryNone:             "Not informed",
		app.MessageTitleClosed:            "[Closed]",
		app.MessageNoticeGone:             "This job is no longer available.",
		app.MessageDateFormat:             "01/02/2006",
		app.MessageLocale:                 "en",
		app.PeriodKey(domain.PeriodHour):  "Hour",
		app.PeriodKey(domain.PeriodMonth): "Month",
		app.PeriodKey(domain.PeriodYear):  "Year",
	}
	maps.Copy(messages, testkit.TagMessages())
	for _, level := range domain.Levels() {
		messages[app.RoleKey(app.RoleKindLevel, string(level))] = "L-" + string(level)
	}
	return messages
}

func newGoneHarness(t *testing.T, server *goneServer) *goneHarness {
	t.Helper()
	server.t = t
	srv := testkit.NewServer(t, server)
	client := clientFor(srv.URL)
	renderer, err := app.NewPostRenderer(goneMessages())
	if err != nil {
		t.Fatalf("NewPostRenderer: %v", err)
	}
	w := &waits{}
	poster, err := discord.NewGonePoster(testkit.FixedRenderer(renderer), client, defaultRetry(), w.wait)
	if err != nil {
		t.Fatalf("NewGonePoster: %v", err)
	}
	return &goneHarness{poster: poster, server: server, waits: w}
}

func goneJob(t *testing.T) domain.Job {
	t.Helper()
	return testkit.ContractJob(t, "Backend engineer", "https://jobs.example/1")
}

func goneClose(t *testing.T) app.GonePost {
	return app.GonePost{Job: goneJob(t), ThreadID: goneThreadID, Action: app.GoneActionClose}
}

func (g goneRequest) String() string { return g.method + " " + g.path }

func TestGonePosterClosesAPostInTheOrderTitleBodyThenLock(t *testing.T) {
	h := newGoneHarness(t, &goneServer{})

	if err := h.poster.Apply(t.Context(), goneClose(t)); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	calls := h.server.calls()
	if len(calls) != 3 {
		t.Fatalf("%d requests, want 3: %v", len(calls), calls)
	}
	if calls[0].method != http.MethodPatch || !strings.HasSuffix(calls[0].path, "/channels/"+goneThreadID) {
		t.Fatalf("first request = %v, want the title edit of the thread", calls[0])
	}
	if title, _ := calls[0].body["name"].(string); !strings.HasPrefix(title, "[Closed] [PT · ") || len(utf16.Encode([]rune(title))) > 100 {
		t.Fatalf("title = %q, want the marker first and at most 100 units", title)
	}
	if !strings.HasSuffix(calls[1].path, "/channels/"+goneThreadID+"/messages/"+goneThreadID) {
		t.Fatalf("second request = %v, want the edit of the starter message", calls[1])
	}
	if text := layoutPostText(t, calls[1].body); !strings.HasPrefix(text, closedBodyStart) {
		t.Fatalf("text = %q, want the notice first", text)
	}
	if calls[2].body["archived"] != true || calls[2].body["locked"] != true {
		t.Fatalf("third request body = %v, want archived and locked", calls[2].body)
	}
}

const closedBodyStart = "This job is no longer available.\nRole: Backend engineer\nCompany: Acme"

func TestGonePosterClosesAnOlderPostAsAClassicMessage(t *testing.T) {
	h := newGoneHarness(t, &goneServer{})
	post := goneClose(t)
	post.ClassicPost = true

	if err := h.poster.Apply(t.Context(), post); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	calls := h.server.calls()
	if len(calls) != 3 {
		t.Fatalf("%d requests, want 3: %v", len(calls), calls)
	}
	edit := calls[1].body
	content, _ := edit["content"].(string)
	if !strings.HasPrefix(content, closedBodyStart) || len(utf16.Encode([]rune(content))) > 2000 {
		t.Fatalf("content = %q, want the notice first and at most 2000 units", content)
	}
	if components, found := edit["components"]; found {
		t.Fatalf("components = %v, want none in a classic message", components)
	}
	if edit["flags"] != float64(disgodiscord.MessageFlagSuppressEmbeds) {
		t.Fatalf("flags = %v, want only the link preview suppressed", edit["flags"])
	}
	if calls[2].body["archived"] != true || calls[2].body["locked"] != true {
		t.Fatalf("third request body = %v, want archived and locked", calls[2].body)
	}
}

func TestGonePosterNeverAllowsAMentionOnAnEdit(t *testing.T) {
	for name, classic := range map[string]bool{"Components V2": false, "classic": true} {
		t.Run(name, func(t *testing.T) {
			h := newGoneHarness(t, &goneServer{})
			post := goneClose(t)
			post.ClassicPost = classic

			if err := h.poster.Apply(t.Context(), post); err != nil {
				t.Fatalf("Apply: %v", err)
			}

			edit := h.server.calls()[1]
			if body := fmt.Sprint(edit.body); strings.Contains(body, "<@") {
				t.Fatalf("body = %q, want no role mention", body)
			}
			allowed, ok := edit.body["allowed_mentions"].(map[string]any)
			if !ok {
				t.Fatalf("allowed_mentions = %v, want an object", edit.body["allowed_mentions"])
			}
			for _, key := range []string{"parse", "roles", "users"} {
				if list, ok := allowed[key].([]any); !ok || len(list) != 0 {
					t.Fatalf("%s = %v, want an empty list", key, allowed[key])
				}
			}
		})
	}
}

func TestGonePosterDeletesAPost(t *testing.T) {
	h := newGoneHarness(t, &goneServer{})
	post := goneClose(t)
	post.Action = app.GoneActionDelete

	if err := h.poster.Apply(t.Context(), post); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	calls := h.server.calls()
	if len(calls) != 1 || calls[0].method != http.MethodDelete || !strings.HasSuffix(calls[0].path, "/channels/"+goneThreadID) {
		t.Fatalf("requests = %v, want one delete of the thread", calls)
	}
}

func TestGonePosterCountsAMissingPostAsDone(t *testing.T) {
	for _, action := range []app.GoneAction{app.GoneActionDelete, app.GoneActionClose} {
		t.Run(fmt.Sprint(action), func(t *testing.T) {
			h := newGoneHarness(t, &goneServer{statusFor: map[string][]int{
				"delete": {http.StatusNotFound}, "title": {http.StatusNotFound},
			}})
			post := goneClose(t)
			post.Action = action

			if err := h.poster.Apply(t.Context(), post); err != nil {
				t.Fatalf("Apply = %v, want no error for a post that no longer exists", err)
			}
			if got := len(h.server.calls()); got != 1 {
				t.Fatalf("%d requests, want 1: nothing is tried after the post is gone", got)
			}
		})
	}
}

func TestGonePosterWaitsAndRetriesOnARateLimit(t *testing.T) {
	h := newGoneHarness(t, &goneServer{
		statusFor:  map[string][]int{"lock": {http.StatusTooManyRequests, http.StatusTooManyRequests}},
		retryAfter: "2",
	})

	if err := h.poster.Apply(t.Context(), goneClose(t)); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if len(h.waits.durations) != 2 || h.waits.durations[0].Seconds() != 2 {
		t.Fatalf("waits = %v, want two waits of the Retry-After time", h.waits.durations)
	}
	if got := len(h.server.calls()); got != 5 {
		t.Fatalf("%d requests, want 5 (title, body, lock three times)", got)
	}
}

func TestGonePosterGivesUpAfterTheBoundedAttempts(t *testing.T) {
	h := newGoneHarness(t, &goneServer{
		statusFor: map[string][]int{"title": {429, 429, 429, 429, 429}},
	})

	err := h.poster.Apply(t.Context(), goneClose(t))

	if !errors.Is(err, discord.ErrRateLimited) {
		t.Fatalf("Apply = %v, want ErrRateLimited", err)
	}
	if got := len(h.server.calls()); got != 3 {
		t.Fatalf("%d requests, want 3 (the attempts of the retry policy)", got)
	}
}

func TestGonePosterNamesManageThreadsWhenThePermissionIsMissing(t *testing.T) {
	for _, action := range []app.GoneAction{app.GoneActionClose, app.GoneActionDelete} {
		t.Run(fmt.Sprint(action), func(t *testing.T) {
			h := newGoneHarness(t, &goneServer{statusFor: map[string][]int{
				"title": {http.StatusForbidden}, "delete": {http.StatusForbidden},
			}})
			post := goneClose(t)
			post.Action = action

			err := h.poster.Apply(t.Context(), post)

			var missing *discord.MissingPermissionError
			if !errors.As(err, &missing) || missing.Permission != "ManageThreads" {
				t.Fatalf("Apply = %v, want a MissingPermissionError naming ManageThreads", err)
			}
			if !errors.Is(err, discord.ErrMissingPermission) {
				t.Fatalf("Apply = %v, want it to match ErrMissingPermission", err)
			}
			if got := len(h.server.calls()); got != 1 {
				t.Fatalf("%d requests, want 1: nothing changes after the refusal", got)
			}
		})
	}
}

func TestGonePosterLeavesAnotherDiscordErrorToTheCaller(t *testing.T) {
	h := newGoneHarness(t, &goneServer{statusFor: map[string][]int{"lock": {http.StatusInternalServerError}}})

	err := h.poster.Apply(t.Context(), goneClose(t))

	var missing *discord.MissingPermissionError
	var restErr *rest.Error
	if err == nil || errors.As(err, &missing) || !errors.As(err, &restErr) {
		t.Fatalf("Apply = %v, want the Discord error and not a permission error", err)
	}
}

func TestGonePosterNamesTheStepStatusAndCodeOfAFailure(t *testing.T) {
	cases := map[string]struct {
		action app.GoneAction
		status int
		code   int
	}{
		"title":  {action: app.GoneActionClose, status: http.StatusInternalServerError, code: 0},
		"body":   {action: app.GoneActionClose, status: http.StatusForbidden, code: 50013},
		"lock":   {action: app.GoneActionClose, status: http.StatusBadRequest, code: 50035},
		"delete": {action: app.GoneActionDelete, status: http.StatusForbidden, code: 50001},
	}
	for step, c := range cases {
		t.Run(step, func(t *testing.T) {
			h := newGoneHarness(t, &goneServer{statusFor: map[string][]int{step: {c.status}}, code: c.code})
			post := goneClose(t)
			post.Action = c.action

			err := h.poster.Apply(t.Context(), post)

			var failed *app.GonePostError
			if !errors.As(err, &failed) {
				t.Fatalf("Apply = %v, want a GonePostError", err)
			}
			if failed.Step != step || failed.Status != c.status || failed.Code != c.code {
				t.Fatalf("failure = step %q status %d code %d, want %q %d %d",
					failed.Step, failed.Status, failed.Code, step, c.status, c.code)
			}
		})
	}
}

func TestGonePosterRefusesAnActionItDoesNotKnow(t *testing.T) {
	h := newGoneHarness(t, &goneServer{})
	post := goneClose(t)
	post.Action = app.GoneActionNone

	if err := h.poster.Apply(t.Context(), post); err == nil {
		t.Fatal("Apply = nil, want an error for the action none")
	}
	if got := len(h.server.calls()); got != 0 {
		t.Fatalf("%d requests, want none", got)
	}
}

func TestNewGonePosterNeedsItsParts(t *testing.T) {
	renderer, err := app.NewPostRenderer(goneMessages())
	if err != nil {
		t.Fatalf("NewPostRenderer: %v", err)
	}
	renderers := testkit.FixedRenderer(renderer)
	client := clientFor("http://127.0.0.1:1")
	w := &waits{}
	cases := map[string]func() (*discord.GonePoster, error){
		"channels": func() (*discord.GonePoster, error) {
			return discord.NewGonePoster(renderers, nil, defaultRetry(), w.wait)
		},
		"wait": func() (*discord.GonePoster, error) {
			return discord.NewGonePoster(renderers, client, defaultRetry(), nil)
		},
		"attempts": func() (*discord.GonePoster, error) {
			return discord.NewGonePoster(renderers, client, discord.RetryPolicy{Backoff: 1}, w.wait)
		},
		"backoff": func() (*discord.GonePoster, error) {
			return discord.NewGonePoster(renderers, client, discord.RetryPolicy{MaxAttempts: 1}, w.wait)
		},
	}
	for name, build := range cases {
		if poster, err := build(); err == nil {
			t.Errorf("%s: NewGonePoster = %+v, want an error", name, poster)
		}
	}
}
