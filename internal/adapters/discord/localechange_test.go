package discord_test

import (
	"log/slog"
	"net/http"
	"strings"
	"testing"

	disgogateway "github.com/disgoorg/disgo/gateway"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

type botAndThreadServer struct {
	*discordRecorder
	thread *goneServer
}

func (s botAndThreadServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/channels/"+goneThreadID) {
		s.thread.ServeHTTP(w, r)
		return
	}
	s.discordRecorder.ServeHTTP(w, r)
}

func changeLocale(t *testing.T, store app.SetupStore, locale string) {
	t.Helper()
	record, err := app.NewSetupRecord("1", "1000", locale)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
}

func TestPreviewFollowsAChangeOfLocaleWithoutARestart(t *testing.T) {
	store := setupStore(t, app.LocaleEnglish)
	h := newBotHarnessWith(t, nil, store)
	if err := h.bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	changeLocale(t, store, app.LocalePortuguese)

	h.handler(h.gateway, disgogateway.EventTypeInteractionCreate, 5, interactionEventIn(t, "preview", "pt-BR"))
	h.bot.Close(t.Context())

	text := h.recorder.replyText(t)
	if !strings.Contains(text, "Remoto") || !strings.Contains(text, "CLT/Efetivo") {
		t.Fatalf("reply = %q, want the sample post in the new locale", text)
	}
}

func TestAClosedPostFollowsAChangeOfLocaleWithoutARestart(t *testing.T) {
	store := setupStore(t, app.LocaleEnglish)
	thread := &goneServer{t: t}
	srv := testkit.NewServer(t, botAndThreadServer{discordRecorder: &discordRecorder{t: t}, thread: thread})
	bot, err := discord.NewBot(t.Context(), botConfig(), store, bundles(t), testkit.TagEmoji(t),
		slog.New(slog.DiscardHandler), discord.WithRESTURL(srv.URL))
	if err != nil {
		t.Fatalf("NewBot: %v", err)
	}
	t.Cleanup(func() { bot.Close(t.Context()) })
	changeLocale(t, store, app.LocalePortuguese)

	if err := bot.GonePoster().Apply(t.Context(), goneClose(t)); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	calls := thread.calls()
	if len(calls) == 0 {
		t.Fatal("no request reached the thread")
	}
	if title, _ := calls[0].body["name"].(string); !strings.HasPrefix(title, "[Encerrada] ") {
		t.Fatalf("title = %q, want the marker of the new locale", title)
	}
}
