package discord_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	disgo "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"

	adapter "vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

const (
	guideForumID  = snowflake.ID(1000)
	guideThreadID = snowflake.ID(2000)
)

type guideServer struct {
	t                *testing.T
	forumID          snowflake.ID
	threadID         snowflake.ID
	botPerms         disgo.Permissions
	everyonePerms    disgo.Permissions
	channelOverwrite *disgo.RolePermissionOverwrite

	threadMissing  bool
	messageMissing bool
	threadPinned   bool
	threadArchived bool

	pinStatus  int
	pinCode    int
	editStatus int
	editCode   int
	postStatus int
	postCode   int

	createdPosts   []map[string]any
	threadPatches  []map[string]any
	messagePatches []map[string]any
	messageReads   int
}

func (s *guideServer) reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.t.Errorf("guideServer encode: %v", err)
	}
}

func (s *guideServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet && path == fmt.Sprintf("/channels/%d", s.forumID):
		var overwrites []map[string]any
		if s.channelOverwrite != nil {
			overwrites = append(overwrites, map[string]any{
				"id":    fmt.Sprint(s.channelOverwrite.RoleID),
				"type":  0,
				"allow": bits(s.channelOverwrite.Allow),
				"deny":  bits(s.channelOverwrite.Deny),
			})
		}
		s.reply(w, http.StatusOK, map[string]any{
			"id":                    fmt.Sprint(s.forumID),
			"type":                  15,
			"guild_id":              fmt.Sprint(guildID),
			"name":                  "vacant-jobs",
			"permission_overwrites": overwrites,
		})
	case r.Method == http.MethodGet && path == fmt.Sprintf("/guilds/%d/roles", guildID):
		s.reply(w, http.StatusOK, []map[string]any{
			{"id": fmt.Sprint(everyoneRole), "name": "@everyone", "permissions": bits(s.everyonePerms), "position": 0},
			{"id": fmt.Sprint(botRoleID), "name": "vacant", "permissions": bits(s.botPerms), "position": 1},
		})
	case r.Method == http.MethodGet && path == fmt.Sprintf("/guilds/%d/members/%d", guildID, botID):
		s.reply(w, http.StatusOK, map[string]any{
			"user":  map[string]any{"id": fmt.Sprint(botID), "username": "vacant", "discriminator": "0"},
			"roles": []string{fmt.Sprint(botRoleID)},
		})
	case r.Method == http.MethodPost && path == fmt.Sprintf("/channels/%d/threads", s.forumID):
		if s.postStatus != 0 {
			s.reply(w, s.postStatus, map[string]any{"code": s.postCode, "message": "tag required"})
			return
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			s.t.Errorf("read post body: %v", err)
		}
		var sent map[string]any
		if err := json.Unmarshal(raw, &sent); err != nil {
			s.t.Errorf("decode post body: %v", err)
		}
		s.createdPosts = append(s.createdPosts, sent)
		s.reply(w, http.StatusCreated, map[string]any{
			"id":        fmt.Sprint(s.threadID),
			"type":      11,
			"guild_id":  fmt.Sprint(guildID),
			"parent_id": fmt.Sprint(s.forumID),
			"name":      sent["name"],
			"flags":     0,
		})
	case r.Method == http.MethodGet && path == fmt.Sprintf("/channels/%d", s.threadID):
		if s.threadMissing {
			s.reply(w, http.StatusNotFound, map[string]any{"code": 10003, "message": "Unknown Channel"})
			return
		}
		flags := 0
		if s.threadPinned {
			flags = int(disgo.ChannelFlagPinned)
		}
		s.reply(w, http.StatusOK, map[string]any{
			"id":        fmt.Sprint(s.threadID),
			"type":      11,
			"guild_id":  fmt.Sprint(guildID),
			"parent_id": fmt.Sprint(s.forumID),
			"name":      "guide",
			"flags":     flags,
			"thread_metadata": map[string]any{
				"archived":              s.threadArchived,
				"auto_archive_duration": 1440,
			},
		})
	case r.Method == http.MethodPatch && path == fmt.Sprintf("/channels/%d", s.threadID):
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			s.t.Errorf("read thread patch: %v", err)
		}
		var sent map[string]any
		if err := json.Unmarshal(raw, &sent); err != nil {
			s.t.Errorf("decode thread patch: %v", err)
		}
		if s.pinStatus != 0 && sent["flags"] != nil {
			s.reply(w, s.pinStatus, map[string]any{"code": s.pinCode, "message": "pin limit"})
			return
		}
		s.threadPatches = append(s.threadPatches, sent)
		if flagsVal, ok := sent["flags"].(float64); ok {
			s.threadPinned = disgo.ChannelFlags(flagsVal).Has(disgo.ChannelFlagPinned)
		}
		if arch, ok := sent["archived"].(bool); ok {
			s.threadArchived = arch
		}
		flags := 0
		if s.threadPinned {
			flags = int(disgo.ChannelFlagPinned)
		}
		s.reply(w, http.StatusOK, map[string]any{
			"id":        fmt.Sprint(s.threadID),
			"type":      11,
			"guild_id":  fmt.Sprint(guildID),
			"parent_id": fmt.Sprint(s.forumID),
			"flags":     flags,
		})
	case r.Method == http.MethodGet && path == fmt.Sprintf("/channels/%d/messages/%d", s.threadID, s.threadID):
		s.messageReads++
		if s.messageMissing {
			s.reply(w, http.StatusNotFound, map[string]any{"code": 10008, "message": "Unknown Message"})
			return
		}
		s.reply(w, http.StatusOK, map[string]any{
			"id":         fmt.Sprint(s.threadID),
			"channel_id": fmt.Sprint(s.threadID),
			"content":    "guide",
		})
	case r.Method == http.MethodPatch && path == fmt.Sprintf("/channels/%d/messages/%d", s.threadID, s.threadID):
		if s.editStatus != 0 {
			s.reply(w, s.editStatus, map[string]any{"code": s.editCode, "message": "Unknown Message"})
			return
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			s.t.Errorf("read message patch: %v", err)
		}
		var sent map[string]any
		if err := json.Unmarshal(raw, &sent); err != nil {
			s.t.Errorf("decode message patch: %v", err)
		}
		s.messagePatches = append(s.messagePatches, sent)
		s.reply(w, http.StatusOK, map[string]any{
			"id":         fmt.Sprint(s.threadID),
			"channel_id": fmt.Sprint(s.threadID),
			"content":    sent["content"],
		})
	default:
		s.reply(w, http.StatusNotFound, map[string]any{"code": 0, "message": "unexpected path " + path})
	}
}

func newTestGuideForum(t *testing.T, srv *guideServer) *adapter.GuideForum {
	t.Helper()
	srv.t = t
	httpSrv := testkit.NewServer(t, srv)
	client := clientFor(httpSrv.URL)
	forum, err := adapter.NewGuideForum(botID, client, client, client, client,
		adapter.RetryPolicy{MaxAttempts: 1, Backoff: time.Millisecond},
		func(context.Context, time.Duration) error { return nil })
	if err != nil {
		t.Fatalf("NewGuideForum: %v", err)
	}
	return forum
}

func TestGuideForumCreateGuideSendsSilenceFlagsNoMentionsAndNoTags(t *testing.T) {
	srv := &guideServer{forumID: guideForumID, threadID: guideThreadID}
	forum := newTestGuideForum(t, srv)

	id, err := forum.CreateGuide(t.Context(), fmt.Sprint(guideForumID), "Guide Title", "Guide Body")
	if err != nil || id != fmt.Sprint(guideThreadID) {
		t.Fatalf("CreateGuide = %q, %v; want %d", id, err, guideThreadID)
	}
	if len(srv.createdPosts) != 1 {
		t.Fatalf("createdPosts = %d, want 1", len(srv.createdPosts))
	}
	sent := srv.createdPosts[0]
	if sent["name"] != "Guide Title" {
		t.Fatalf("name = %v, want Guide Title", sent["name"])
	}
	if _, hasTags := sent["applied_tags"]; hasTags {
		t.Fatalf("applied_tags = %v, want omitted", sent["applied_tags"])
	}
	msg, _ := sent["message"].(map[string]any)
	if msg["content"] != "Guide Body" {
		t.Fatalf("content = %v, want Guide Body", msg["content"])
	}
	wantFlags := float64(disgo.MessageFlagSuppressEmbeds | disgo.MessageFlagSuppressNotifications)
	if msg["flags"] != wantFlags {
		t.Fatalf("flags = %v, want %v", msg["flags"], wantFlags)
	}
	mentions, _ := msg["allowed_mentions"].(map[string]any)
	if parse, ok := mentions["parse"].([]any); !ok || len(parse) != 0 {
		t.Fatalf("allowed_mentions = %v, want empty parse list", mentions)
	}
}

func TestGuideForumEditGuideSendsNoMentionsAndUpdatesMessageAndTitle(t *testing.T) {
	srv := &guideServer{forumID: guideForumID, threadID: guideThreadID}
	forum := newTestGuideForum(t, srv)

	if err := forum.EditGuide(t.Context(), fmt.Sprint(guideThreadID), "Updated Title", "Updated Body"); err != nil {
		t.Fatalf("EditGuide: %v", err)
	}
	if len(srv.messagePatches) != 1 || srv.messagePatches[0]["content"] != "Updated Body" {
		t.Fatalf("messagePatches = %v, want Updated Body", srv.messagePatches)
	}
	mentions, _ := srv.messagePatches[0]["allowed_mentions"].(map[string]any)
	if parse, ok := mentions["parse"].([]any); !ok || len(parse) != 0 {
		t.Fatalf("allowed_mentions = %v, want empty parse list", mentions)
	}
	if len(srv.threadPatches) != 1 || srv.threadPatches[0]["name"] != "Updated Title" {
		t.Fatalf("threadPatches = %v, want Updated Title", srv.threadPatches)
	}
}

func TestGuideForumPinUnpinUnarchiveAndReadThread(t *testing.T) {
	srv := &guideServer{forumID: guideForumID, threadID: guideThreadID, threadArchived: true}
	forum := newTestGuideForum(t, srv)

	thread, err := forum.ReadThread(t.Context(), fmt.Sprint(guideThreadID))
	if err != nil || thread.Pinned || !thread.Archived {
		t.Fatalf("ReadThread = %+v, %v; want unpinned and archived", thread, err)
	}
	if err := forum.UnarchiveThread(t.Context(), fmt.Sprint(guideThreadID)); err != nil {
		t.Fatalf("UnarchiveThread: %v", err)
	}
	if err := forum.PinThread(t.Context(), fmt.Sprint(guideThreadID)); err != nil {
		t.Fatalf("PinThread: %v", err)
	}
	thread, err = forum.ReadThread(t.Context(), fmt.Sprint(guideThreadID))
	if err != nil || !thread.Pinned || thread.Archived {
		t.Fatalf("ReadThread after pin = %+v, %v; want pinned and unarchived", thread, err)
	}
	if err := forum.UnpinThread(t.Context(), fmt.Sprint(guideThreadID)); err != nil {
		t.Fatalf("UnpinThread: %v", err)
	}
	thread, err = forum.ReadThread(t.Context(), fmt.Sprint(guideThreadID))
	if err != nil || thread.Pinned {
		t.Fatalf("ReadThread after unpin = %+v, %v; want unpinned", thread, err)
	}
}

func TestGuideForumClassifiesDiscordErrorCodes(t *testing.T) {
	t.Run("10003 on ReadThread", func(t *testing.T) {
		forum := newTestGuideForum(t, &guideServer{forumID: guideForumID, threadID: guideThreadID, threadMissing: true})
		thread, err := forum.ReadThread(t.Context(), fmt.Sprint(guideThreadID))
		var gErr *app.GuideDiscordError
		if !errors.As(err, &gErr) || gErr.Kind != app.GuideErrorUnknownThread || gErr.Code != 10003 || thread != (app.GuideThread{}) {
			t.Fatalf("thread=%+v, err = %v, want GuideErrorUnknownThread (10003)", thread, err)
		}
	})
	t.Run("10008 on StarterMessageExists", func(t *testing.T) {
		forum := newTestGuideForum(t, &guideServer{forumID: guideForumID, threadID: guideThreadID, messageMissing: true})
		exists, err := forum.StarterMessageExists(t.Context(), fmt.Sprint(guideThreadID))
		if err != nil || exists {
			t.Fatalf("StarterMessageExists = %v, %v; want false, nil", exists, err)
		}
	})
	t.Run("10008 on EditGuide", func(t *testing.T) {
		forum := newTestGuideForum(t, &guideServer{forumID: guideForumID, threadID: guideThreadID, editStatus: http.StatusNotFound, editCode: 10008})
		err := forum.EditGuide(t.Context(), fmt.Sprint(guideThreadID), "t", "b")
		var gErr *app.GuideDiscordError
		if !errors.As(err, &gErr) || gErr.Kind != app.GuideErrorUnknownMessage || gErr.Code != 10008 {
			t.Fatalf("err = %v, want GuideErrorUnknownMessage (10008)", err)
		}
	})
	t.Run("30047 on PinThread", func(t *testing.T) {
		forum := newTestGuideForum(t, &guideServer{forumID: guideForumID, threadID: guideThreadID, pinStatus: http.StatusBadRequest, pinCode: 30047})
		err := forum.PinThread(t.Context(), fmt.Sprint(guideThreadID))
		var gErr *app.GuideDiscordError
		if !errors.As(err, &gErr) || gErr.Kind != app.GuideErrorPinLimit || gErr.Code != 30047 {
			t.Fatalf("err = %v, want GuideErrorPinLimit (30047)", err)
		}
	})
	t.Run("40067 on CreateGuide", func(t *testing.T) {
		forum := newTestGuideForum(t, &guideServer{forumID: guideForumID, threadID: guideThreadID, postStatus: http.StatusBadRequest, postCode: 40067})
		id, err := forum.CreateGuide(t.Context(), fmt.Sprint(guideForumID), "t", "b")
		var gErr *app.GuideDiscordError
		if !errors.As(err, &gErr) || gErr.Kind != app.GuideErrorOther || gErr.Code != 40067 || gErr.Status != http.StatusBadRequest || id != "" {
			t.Fatalf("id=%q, err = %v, want GuideErrorOther (400, 40067)", id, err)
		}
	})
}

func TestGuideForumChecksReadMessageHistoryPermission(t *testing.T) {
	cases := map[string]struct {
		everyone  disgo.Permissions
		bot       disgo.Permissions
		overwrite *disgo.RolePermissionOverwrite
		want      bool
	}{
		"granted to bot role": {
			bot:  disgo.PermissionReadMessageHistory,
			want: true,
		},
		"missing": {
			bot:  disgo.PermissionViewChannel,
			want: false,
		},
		"denied by channel overwrite": {
			bot: disgo.PermissionReadMessageHistory,
			overwrite: &disgo.RolePermissionOverwrite{
				RoleID: everyoneRole,
				Deny:   disgo.PermissionReadMessageHistory,
			},
			want: false,
		},
		"administrator bypasses overwrite": {
			bot: disgo.PermissionAdministrator,
			overwrite: &disgo.RolePermissionOverwrite{
				RoleID: everyoneRole,
				Deny:   disgo.PermissionReadMessageHistory,
			},
			want: true,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv := &guideServer{
				forumID:          guideForumID,
				threadID:         guideThreadID,
				everyonePerms:    tc.everyone,
				botPerms:         tc.bot,
				channelOverwrite: tc.overwrite,
			}
			forum := newTestGuideForum(t, srv)
			got, err := forum.HasReadMessageHistory(t.Context(), fmt.Sprint(guideForumID))
			if err != nil || got != tc.want {
				t.Fatalf("HasReadMessageHistory = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}
