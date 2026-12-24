package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"vacant/internal/domain"
)

var (
	ErrInvalidSetupRecord = errors.New("invalid setup record")
	ErrInvalidRoleRecord  = errors.New("invalid role record")
	ErrRoleRecordExists   = errors.New("role record already exists")
)

const (
	LocalePortuguese = "pt-BR"
	LocaleEnglish    = "en"
)

type SetupRecord struct {
	GuildID       string
	ForumID       string
	Locale        string
	LogForumID    string
	GuideThreadID string
	GuideTextHash string
}

func NewSetupRecord(guildID, forumID, locale string) (SetupRecord, error) {
	if guildID == "" {
		return SetupRecord{}, fmt.Errorf("%w: empty guild id", ErrInvalidSetupRecord)
	}
	if forumID == "" {
		return SetupRecord{}, fmt.Errorf("%w: empty forum id", ErrInvalidSetupRecord)
	}
	if locale != LocalePortuguese && locale != LocaleEnglish {
		return SetupRecord{}, fmt.Errorf("%w: unknown locale %q", ErrInvalidSetupRecord, locale)
	}
	return SetupRecord{GuildID: guildID, ForumID: forumID, Locale: locale}, nil
}

type RoleKind string

const (
	RoleKindArea  RoleKind = "area"
	RoleKindLevel RoleKind = "level"
)

type RoleRecord struct {
	Kind  RoleKind
	Value string
	ID    string
}

func NewRoleRecord(kind RoleKind, value, id string) (RoleRecord, error) {
	if id == "" {
		return RoleRecord{}, fmt.Errorf("%w: empty role id", ErrInvalidRoleRecord)
	}
	var known bool
	switch kind {
	case RoleKindArea:
		known = slices.Contains(domain.Areas(), domain.Area(value))
	case RoleKindLevel:
		known = slices.Contains(domain.Levels(), domain.Level(value))
	default:
		return RoleRecord{}, fmt.Errorf("%w: unknown kind %q", ErrInvalidRoleRecord, kind)
	}
	if !known {
		return RoleRecord{}, fmt.Errorf("%w: unknown %s %q", ErrInvalidRoleRecord, kind, value)
	}
	return RoleRecord{Kind: kind, Value: value, ID: id}, nil
}

type SetupReader interface {
	ReadSetup(ctx context.Context) (SetupRecord, bool, error)
}

type SetupStore interface {
	SetupReader
	WriteSetup(ctx context.Context, record SetupRecord) error
}

type LogPostStore interface {
	LogPostThread(ctx context.Context, source string) (string, bool, error)
	RecordLogPostThread(ctx context.Context, source, threadID string) error
}

type RecordStore interface {
	SetupStore
	RoleStore
	LogPostStore
}

type RoleReader interface {
	ListRoles(ctx context.Context) ([]RoleRecord, error)
}

type RoleStore interface {
	RoleReader
	AddRole(ctx context.Context, record RoleRecord) error
	DeleteRole(ctx context.Context, kind RoleKind, value string) error
}
