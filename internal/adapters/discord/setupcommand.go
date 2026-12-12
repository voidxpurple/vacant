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
	SetupName = "setup"

	MessageSetupDescription = "command.setup.description"
	MessageSetupDone        = "command.setup.done"
	MessageSetupDoneExtra   = "command.setup.done_extra"
	MessageSetupMissing     = "command.setup.missing"
	MessageSetupTooMany     = "command.setup.too_many"
	MessageSetupNotForum    = "command.setup.not_forum"
)

const listSeparator = ", "

func NewSetupCommand(setup *app.SetupForum) Command {
	return Command{
		Name: SetupName,
		Handler: func(ctx context.Context, _ Call) (Reply, error) {
			report, err := setup.Run(ctx)
			var tooMany *app.TooManyTagsError
			switch {
			case errors.As(err, &tooMany):
				return Reply{Key: MessageSetupTooMany, Values: map[string]string{
					"extra": strings.Join(tooMany.Extra, listSeparator),
				}}, nil
			case errors.Is(err, ErrNotAForum):
				return Reply{Key: MessageSetupNotForum}, nil
			case err != nil:
				return Reply{}, fmt.Errorf("set up the forum: %w", err)
			case len(report.Missing) > 0:
				return Reply{Key: MessageSetupMissing, Values: map[string]string{
					"permissions": strings.Join(report.Missing, listSeparator),
				}}, nil
			}
			values := map[string]string{
				"created": strconv.Itoa(len(report.Tags.Created)),
				"total":   strconv.Itoa(len(app.WantedTags())),
			}
			if len(report.Tags.Extra) > 0 {
				values["extra"] = strings.Join(report.Tags.Extra, listSeparator)
				return Reply{Key: MessageSetupDoneExtra, Values: values}, nil
			}
			return Reply{Key: MessageSetupDone, Values: values}, nil
		},
	}
}
