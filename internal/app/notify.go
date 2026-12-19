package app

import (
	"context"
	"fmt"
)

type NotifyAction string

const (
	NotifyActionAdd    NotifyAction = "add"
	NotifyActionRemove NotifyAction = "remove"
)

type NotifyRequest struct {
	GuildID string
	UserID  string
	Action  NotifyAction
	Area    string
	Level   string
}

type MemberRoles interface {
	AddMemberRole(ctx context.Context, guildID, userID, roleID string) error
	RemoveMemberRole(ctx context.Context, guildID, userID, roleID string) error
}

type Notify struct {
	store   RoleReader
	members MemberRoles
}

func NewNotify(store RoleReader, members MemberRoles) *Notify {
	return &Notify{store: store, members: members}
}

func (n *Notify) Run(ctx context.Context, request NotifyRequest) (bool, error) {
	records, err := n.store.ListRoles(ctx)
	if err != nil {
		return false, fmt.Errorf("read the role records: %w", err)
	}
	wanted := wantedRoleRecords(request.Area, request.Level)
	ids := make([]string, 0, len(wanted))
	for _, role := range wanted {
		id, found := roleID(records, role.Kind, role.Value)
		if !found {
			return true, nil
		}
		ids = append(ids, id)
	}
	for _, id := range ids {
		var opErr error
		if request.Action == NotifyActionAdd {
			opErr = n.members.AddMemberRole(ctx, request.GuildID, request.UserID, id)
		} else {
			opErr = n.members.RemoveMemberRole(ctx, request.GuildID, request.UserID, id)
		}
		if opErr != nil {
			return false, fmt.Errorf("change the notification role %s: %w", id, opErr)
		}
	}
	return false, nil
}

func wantedRoleRecords(area, level string) []RoleRecord {
	var records []RoleRecord
	if area != "" {
		records = append(records, RoleRecord{Kind: RoleKindArea, Value: area})
	}
	if level != "" {
		records = append(records, RoleRecord{Kind: RoleKindLevel, Value: level})
	}
	return records
}

func roleID(records []RoleRecord, kind RoleKind, value string) (string, bool) {
	for _, record := range records {
		if record.Kind == kind && record.Value == value {
			return record.ID, true
		}
	}
	return "", false
}
