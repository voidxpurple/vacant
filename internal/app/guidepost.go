package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

const (
	GuideTitleKey = "guide.title"
	GuideBodyKey  = "guide.body"
)

type GuideThread struct {
	ID       string
	Pinned   bool
	Archived bool
}

type GuideErrorKind int

const (
	GuideErrorOther GuideErrorKind = iota
	GuideErrorUnknownThread
	GuideErrorUnknownMessage
	GuideErrorPinLimit
)

type GuideDiscordError struct {
	Kind   GuideErrorKind
	Status int
	Code   int
	Err    error
}

func (e *GuideDiscordError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("discord error %d (code %d)", e.Status, e.Code)
}

func (e *GuideDiscordError) Unwrap() error { return e.Err }

type GuideForum interface {
	ReadThread(ctx context.Context, threadID string) (GuideThread, error)
	HasReadMessageHistory(ctx context.Context, forumID string) (bool, error)
	StarterMessageExists(ctx context.Context, threadID string) (bool, error)
	CreateGuide(ctx context.Context, forumID, title, body string) (string, error)
	UnarchiveThread(ctx context.Context, threadID string) error
	EditGuide(ctx context.Context, threadID, title, body string) error
	PinThread(ctx context.Context, threadID string) error
	UnpinThread(ctx context.Context, threadID string) error
}

type GuidePost struct {
	store   SetupStore
	forum   GuideForum
	bundles map[string]Messages
	log     *slog.Logger
}

func NewGuidePost(
	store SetupStore,
	forum GuideForum,
	bundles map[string]Messages,
	log *slog.Logger,
) (*GuidePost, error) {
	if store == nil {
		return nil, errors.New("guide post needs a setup store")
	}
	if forum == nil {
		return nil, errors.New("guide post needs a guide forum")
	}
	if len(bundles) == 0 {
		return nil, fmt.Errorf("%w: no message bundles for guide post", ErrMissingMessage)
	}
	for locale, messages := range bundles {
		if strings.TrimSpace(messages[GuideTitleKey]) == "" {
			return nil, fmt.Errorf("%w: %s in locale %q", ErrMissingMessage, GuideTitleKey, locale)
		}
		if strings.TrimSpace(messages[GuideBodyKey]) == "" {
			return nil, fmt.Errorf("%w: %s in locale %q", ErrMissingMessage, GuideBodyKey, locale)
		}
	}
	return &GuidePost{store: store, forum: forum, bundles: bundles, log: log}, nil
}

func GuideTextHash(title, body string) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%d:%s\x00%d:%s", len(title), title, len(body), body))
	return hex.EncodeToString(sum[:])
}

func (g *GuidePost) Ensure(ctx context.Context) {
	record, found, err := g.store.ReadSetup(ctx)
	if err != nil {
		g.warnError(ctx, "cannot read setup record for guide post", err)
		return
	}
	if !found || record.ForumID == "" {
		return
	}
	messages, ok := g.bundles[record.Locale]
	if !ok {
		g.warnError(ctx, "no message bundle for guide post locale", fmt.Errorf("locale %q", record.Locale))
		return
	}
	title, body := messages[GuideTitleKey], messages[GuideBodyKey]
	wantHash := GuideTextHash(title, body)
	if record.GuideThreadID == "" {
		g.createAndPin(ctx, record, title, body, wantHash)
		return
	}
	thread, err := g.forum.ReadThread(ctx, record.GuideThreadID)
	if err != nil {
		if isGuideError(err, GuideErrorUnknownThread) {
			g.createAndPin(ctx, record, title, body, wantHash)
			return
		}
		g.warnError(ctx, "cannot read guide post thread", err)
		return
	}
	exists, err := g.checkOptionalMessage(ctx, record.ForumID, thread.ID)
	if err != nil {
		if isGuideError(err, GuideErrorUnknownThread) {
			g.createAndPin(ctx, record, title, body, wantHash)
			return
		}
		g.warnError(ctx, "cannot inspect guide post message", err)
		return
	}
	if !exists {
		g.replaceGuide(ctx, record, thread, title, body, wantHash)
		return
	}
	g.syncExistingGuide(ctx, record, thread, title, body, wantHash)
}

func (g *GuidePost) checkOptionalMessage(ctx context.Context, forumID, threadID string) (bool, error) {
	canRead, err := g.forum.HasReadMessageHistory(ctx, forumID)
	if err != nil {
		return false, fmt.Errorf("check read message history: %w", err)
	}
	if !canRead {
		return true, nil
	}
	exists, err := g.forum.StarterMessageExists(ctx, threadID)
	if err != nil {
		return false, fmt.Errorf("read guide starter message: %w", err)
	}
	return exists, nil
}

func (g *GuidePost) syncExistingGuide(
	ctx context.Context,
	record SetupRecord,
	thread GuideThread,
	title, body, wantHash string,
) {
	needEdit := record.GuideTextHash != wantHash
	needPin := !thread.Pinned
	if !needEdit && !needPin {
		return
	}
	if thread.Archived {
		if err := g.forum.UnarchiveThread(ctx, thread.ID); err != nil {
			if isGuideError(err, GuideErrorUnknownThread) {
				g.createAndPin(ctx, record, title, body, wantHash)
				return
			}
			g.warnError(ctx, "cannot unarchive guide post", err)
			return
		}
	}
	if needEdit {
		if err := g.forum.EditGuide(ctx, thread.ID, title, body); err != nil {
			switch {
			case isGuideError(err, GuideErrorUnknownThread):
				g.createAndPin(ctx, record, title, body, wantHash)
			case isGuideError(err, GuideErrorUnknownMessage):
				g.replaceGuide(ctx, record, thread, title, body, wantHash)
			default:
				g.warnError(ctx, "cannot edit guide post", err)
			}
			return
		}
		record.GuideTextHash = wantHash
		if err := g.store.WriteSetup(ctx, record); err != nil {
			g.warnError(ctx, "cannot record guide post hash", err)
			return
		}
	}
	if needPin {
		g.pinThread(ctx, record, thread.ID, title, body, wantHash)
	}
}

func (g *GuidePost) replaceGuide(
	ctx context.Context,
	record SetupRecord,
	former GuideThread,
	title, body, wantHash string,
) {
	if former.Pinned {
		if former.Archived {
			if err := g.forum.UnarchiveThread(ctx, former.ID); err != nil && !isGuideError(err, GuideErrorUnknownThread) {
				g.warnError(ctx, "cannot unarchive former guide post", err)
				return
			}
		}
		if err := g.forum.UnpinThread(ctx, former.ID); err != nil && !isGuideError(err, GuideErrorUnknownThread) {
			g.warnError(ctx, "cannot unpin former guide post", err)
			return
		}
	}
	g.createAndPin(ctx, record, title, body, wantHash)
}

func (g *GuidePost) createAndPin(ctx context.Context, record SetupRecord, title, body, wantHash string) {
	threadID, err := g.forum.CreateGuide(ctx, record.ForumID, title, body)
	if err != nil {
		g.warnError(ctx, "cannot create guide post", err)
		return
	}
	record.GuideThreadID = threadID
	record.GuideTextHash = wantHash
	if err := g.store.WriteSetup(ctx, record); err != nil {
		g.warnError(ctx, "cannot record guide post", err)
		return
	}
	g.pinThread(ctx, record, threadID, title, body, wantHash)
}

func (g *GuidePost) pinThread(
	ctx context.Context,
	record SetupRecord,
	threadID, title, body, wantHash string,
) {
	err := g.forum.PinThread(ctx, threadID)
	if err == nil {
		return
	}
	if isGuideError(err, GuideErrorUnknownThread) && threadID == record.GuideThreadID {
		g.createAndPin(ctx, record, title, body, wantHash)
		return
	}
	if isGuideError(err, GuideErrorPinLimit) {
		g.warnError(ctx, "cannot pin guide post: another post is pinned", err)
		return
	}
	g.warnError(ctx, "cannot pin guide post", err)
}

func (g *GuidePost) warnError(ctx context.Context, msg string, err error) {
	if g.log == nil {
		return
	}
	var discordErr *GuideDiscordError
	if errors.As(err, &discordErr) {
		g.log.WarnContext(ctx, msg, "status", discordErr.Status, "code", discordErr.Code, "error", err)
		return
	}
	g.log.WarnContext(ctx, msg, "status", 0, "code", 0, "error", err)
}

func isGuideError(err error, kind GuideErrorKind) bool {
	var discordErr *GuideDiscordError
	return errors.As(err, &discordErr) && discordErr.Kind == kind
}
