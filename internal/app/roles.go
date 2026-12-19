package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"vacant/internal/domain"
)

var (
	ErrRoleLimit   = errors.New("guild role limit reached")
	ErrSetupNeeded = errors.New("setup is needed")
)

type GuildRole struct {
	ID       string
	Name     string
	Position int
}

type RoleGuild interface {
	MissingPermissions(ctx context.Context, guildID, forumID string) ([]string, error)
	Roles(ctx context.Context, guildID string) ([]GuildRole, error)
	BotPosition(ctx context.Context, guildID string) (int, error)
	CreateRole(ctx context.Context, guildID, name string) (string, error)
	RenameRole(ctx context.Context, guildID, id, name string) error
	DeleteRole(ctx context.Context, guildID, id string) error
}

type RoleSetupStore interface {
	SetupReader
	RoleStore
}

func RoleKey(kind RoleKind, value string) string { return "role." + string(kind) + "." + value }

type roleSlot struct {
	kind  RoleKind
	value string
}

func roleSlots() []roleSlot {
	var slots []roleSlot
	for _, area := range domain.Areas() {
		slots = append(slots, roleSlot{RoleKindArea, string(area)})
	}
	for _, level := range domain.Levels() {
		slots = append(slots, roleSlot{RoleKindLevel, string(level)})
	}
	return slots
}

type RolesSetupReport struct {
	Missing      []string
	TooHigh      []string
	Created      int
	Renamed      int
	Dropped      int
	Total        int
	LimitReached bool
}

type RolesSetup struct {
	store   RoleSetupStore
	guild   RoleGuild
	bundles map[string]Messages
}

func NewRolesSetup(store RoleSetupStore, guild RoleGuild, bundles map[string]Messages) (*RolesSetup, error) {
	for locale, messages := range bundles {
		for _, slot := range roleSlots() {
			if key := RoleKey(slot.kind, slot.value); strings.TrimSpace(messages[key]) == "" {
				return nil, fmt.Errorf("role names of locale %q: %w: %s", locale, ErrMissingMessage, key)
			}
		}
	}
	return &RolesSetup{store: store, guild: guild, bundles: bundles}, nil
}

func (s *RolesSetup) Run(ctx context.Context, guildID string) (RolesSetupReport, error) {
	record, err := readRecordedGuild(ctx, s.store, guildID)
	if err != nil {
		return RolesSetupReport{}, err
	}
	messages, ok := s.bundles[record.Locale]
	if !ok {
		return RolesSetupReport{}, fmt.Errorf("%w: no role names for locale %q", ErrInvalidSetupRecord, record.Locale)
	}
	missing, err := s.guild.MissingPermissions(ctx, guildID, record.ForumID)
	if err != nil {
		return RolesSetupReport{}, fmt.Errorf("inspect the permissions of the bot: %w", err)
	}
	if len(missing) > 0 {
		return RolesSetupReport{Missing: missing}, nil
	}
	existing, err := s.guild.Roles(ctx, guildID)
	if err != nil {
		return RolesSetupReport{}, fmt.Errorf("read the roles of the guild: %w", err)
	}
	recorded, err := s.store.ListRoles(ctx)
	if err != nil {
		return RolesSetupReport{}, fmt.Errorf("read the role records: %w", err)
	}
	position, err := s.guild.BotPosition(ctx, guildID)
	if err != nil {
		return RolesSetupReport{}, fmt.Errorf("read the position of the bot: %w", err)
	}
	if tooHigh := rolesNotBelow(recorded, existing, position); len(tooHigh) > 0 {
		return RolesSetupReport{TooHigh: tooHigh}, nil
	}
	ids := make([]string, len(existing))
	for i, role := range existing {
		ids[i] = role.ID
	}
	report := RolesSetupReport{}
	if err := s.store.DropMissingRoles(ctx, ids); err != nil {
		return RolesSetupReport{}, fmt.Errorf("drop the records of deleted roles: %w", err)
	}
	kept := slices.DeleteFunc(slices.Clone(recorded), func(r RoleRecord) bool { return !slices.Contains(ids, r.ID) })
	report.Dropped = len(recorded) - len(kept)
	report.Total = len(kept)
	for _, slot := range roleSlots() {
		name := messages[RoleKey(slot.kind, slot.value)]
		index := slices.IndexFunc(kept, func(r RoleRecord) bool { return r.Kind == slot.kind && r.Value == slot.value })
		if index >= 0 {
			renamed, err := s.rename(ctx, guildID, kept[index].ID, name, existing)
			if err != nil {
				return report, err
			}
			if renamed {
				report.Renamed++
			}
			continue
		}
		err := s.create(ctx, guildID, slot, name)
		if errors.Is(err, ErrRoleLimit) {
			report.LimitReached = true
			return report, nil
		}
		if err != nil {
			return report, err
		}
		report.Created++
		report.Total++
	}
	return report, nil
}

func (s *RolesSetup) rename(ctx context.Context, guildID, id, name string, existing []GuildRole) (bool, error) {
	index := slices.IndexFunc(existing, func(r GuildRole) bool { return r.ID == id })
	if index < 0 || existing[index].Name == name {
		return false, nil
	}
	if err := s.guild.RenameRole(ctx, guildID, id, name); err != nil {
		return false, fmt.Errorf("rename role %s: %w", id, err)
	}
	return true, nil
}

func (s *RolesSetup) create(ctx context.Context, guildID string, slot roleSlot, name string) error {
	id, err := s.guild.CreateRole(ctx, guildID, name)
	if err != nil {
		return fmt.Errorf("create the %s role %q: %w", slot.kind, slot.value, err)
	}
	record, err := NewRoleRecord(slot.kind, slot.value, id)
	if err == nil {
		err = s.store.AddRole(ctx, record)
	}
	if err != nil {
		cause := fmt.Errorf("record the %s role %q: %w", slot.kind, slot.value, err)
		if undo := s.guild.DeleteRole(ctx, guildID, id); undo != nil {
			return errors.Join(cause, fmt.Errorf("delete the unrecorded role %s: %w", id, undo))
		}
		return cause
	}
	return nil
}

func rolesNotBelow(recorded []RoleRecord, existing []GuildRole, botPosition int) []string {
	var names []string
	for _, record := range recorded {
		index := slices.IndexFunc(existing, func(r GuildRole) bool { return r.ID == record.ID })
		if index >= 0 && existing[index].Position >= botPosition {
			names = append(names, existing[index].Name)
		}
	}
	slices.Sort(names)
	return names
}

func readRecordedGuild(ctx context.Context, reader SetupReader, guildID string) (SetupRecord, error) {
	record, found, err := reader.ReadSetup(ctx)
	if err != nil {
		return SetupRecord{}, fmt.Errorf("read the setup record: %w", err)
	}
	if !found {
		return SetupRecord{}, ErrSetupNeeded
	}
	if record.GuildID != guildID {
		return SetupRecord{}, ErrOtherGuild
	}
	return record, nil
}

type RolesDeleteReport struct {
	Deleted int
}

type RolesDelete struct {
	store RoleSetupStore
	guild RoleGuild
}

func NewRolesDelete(store RoleSetupStore, guild RoleGuild) *RolesDelete {
	return &RolesDelete{store: store, guild: guild}
}

func (d *RolesDelete) Run(ctx context.Context, guildID string) (RolesDeleteReport, error) {
	record, err := readRecordedGuild(ctx, d.store, guildID)
	if err != nil {
		return RolesDeleteReport{}, err
	}
	if record.GuildID != guildID {
		return RolesDeleteReport{}, ErrOtherGuild
	}
	recorded, err := d.store.ListRoles(ctx)
	if err != nil {
		return RolesDeleteReport{}, fmt.Errorf("read the role records: %w", err)
	}
	existing, err := d.guild.Roles(ctx, guildID)
	if err != nil {
		return RolesDeleteReport{}, fmt.Errorf("read the roles of the guild: %w", err)
	}
	var report RolesDeleteReport
	for _, record := range recorded {
		if slices.ContainsFunc(existing, func(r GuildRole) bool { return r.ID == record.ID }) {
			if err := d.guild.DeleteRole(ctx, guildID, record.ID); err != nil {
				return report, fmt.Errorf("delete the %s role %q: %w", record.Kind, record.Value, err)
			}
			report.Deleted++
		}
		if err := d.store.DeleteRole(ctx, record.Kind, record.Value); err != nil {
			return report, fmt.Errorf("drop the record of the %s role %q: %w", record.Kind, record.Value, err)
		}
	}
	return report, nil
}
