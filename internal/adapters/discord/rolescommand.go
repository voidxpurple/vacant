package discord

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"vacant/internal/app"
)

const (
	RolesGroup      = "roles"
	RolesSetupName  = "setup"
	RolesDeleteName = "delete"

	MessageRolesSetupDone  = "command.roles.setup_done"
	MessageRolesDeleteDone = "command.roles.delete_done"
	MessageRolesTooHigh    = "command.roles.too_high"
	MessageRolesLimit      = "command.roles.limit"
)

func NewRolesSetupCommand(setup *app.RolesSetup) Command {
	return Command{
		Group: RolesGroup,
		Name:  RolesSetupName,
		Handler: func(ctx context.Context, call Call) (Reply, error) {
			report, err := setup.Run(ctx, call.GuildID)
			if reply, answered := rolesRecordReply(err); answered {
				return reply, nil
			}
			if err != nil {
				return Reply{}, fmt.Errorf("set up the roles: %w", err)
			}
			created := strconv.Itoa(report.Created)
			switch {
			case len(report.Missing) > 0:
				return Reply{Key: MessageSetupMissing, Values: map[string]string{
					"permissions": strings.Join(report.Missing, listSeparator),
				}}, nil
			case len(report.TooHigh) > 0:
				return Reply{Key: MessageRolesTooHigh, Values: map[string]string{
					"roles": strings.Join(report.TooHigh, listSeparator),
				}}, nil
			case report.LimitReached:
				return Reply{Key: MessageRolesLimit, Values: map[string]string{"created": created}}, nil
			}
			return Reply{Key: MessageRolesSetupDone, Values: map[string]string{
				"created": created,
				"renamed": strconv.Itoa(report.Renamed),
				"dropped": strconv.Itoa(report.Dropped),
				"total":   strconv.Itoa(report.Total),
			}}, nil
		},
	}
}

func NewRolesDeleteCommand(remove *app.RolesDelete) Command {
	return Command{
		Group: RolesGroup,
		Name:  RolesDeleteName,
		Handler: func(ctx context.Context, call Call) (Reply, error) {
			report, err := remove.Run(ctx, call.GuildID)
			if reply, answered := rolesRecordReply(err); answered {
				return reply, nil
			}
			if err != nil {
				return Reply{}, fmt.Errorf("delete the roles: %w", err)
			}
			return Reply{Key: MessageRolesDeleteDone, Values: map[string]string{
				"deleted": strconv.Itoa(report.Deleted),
			}}, nil
		},
	}
}

func rolesRecordReply(err error) (Reply, bool) {
	switch {
	case errors.Is(err, app.ErrOtherGuild):
		return Reply{Key: MessageSetupOtherGuild}, true
	case errors.Is(err, app.ErrSetupNeeded):
		return Reply{Key: MessageSetupNeeded}, true
	}
	return Reply{}, false
}
