package discord

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"vacant/internal/app"
	"vacant/internal/domain"
)

const (
	NotifyRoot = "notify"

	NotifyAddName    = "add"
	NotifyRemoveName = "remove"

	NotifyOptionArea  = "area"
	NotifyOptionLevel = "level"

	MessageNotifyDone    = "command.notify.done"
	MessageNotifyMissing = "command.notify.missing"
)

func NewNotifyCommands(notify *app.Notify) []Command {
	areaChoices := make([]string, len(domain.Areas()))
	for i, value := range domain.Areas() {
		areaChoices[i] = string(value)
	}
	levelChoices := make([]string, len(domain.Levels()))
	for i, value := range domain.Levels() {
		levelChoices[i] = string(value)
	}
	options := []Option{
		{Name: NotifyOptionArea, Choices: areaChoices},
		{Name: NotifyOptionLevel, Choices: levelChoices},
	}
	makeHandler := func(action app.NotifyAction) Handler {
		return func(ctx context.Context, call Call) (Reply, error) {
			area := call.Options[NotifyOptionArea]
			level := call.Options[NotifyOptionLevel]
			if area == "" && level == "" {
				return Reply{}, errors.New("notify needs an area, a level, or both")
			}
			if area != "" && !slices.Contains(areaChoices, area) {
				return Reply{}, fmt.Errorf("unknown area %q", area)
			}
			if level != "" && !slices.Contains(levelChoices, level) {
				return Reply{}, fmt.Errorf("unknown level %q", level)
			}
			missing, err := notify.Run(ctx, app.NotifyRequest{
				GuildID: call.GuildID,
				UserID:  call.UserID,
				Action:  action,
				Area:    area,
				Level:   level,
			})
			if err != nil {
				return Reply{}, fmt.Errorf("notify %s: %w", action, err)
			}
			if missing {
				return Reply{Key: MessageNotifyMissing}, nil
			}
			return Reply{Key: MessageNotifyDone}, nil
		}
	}
	return []Command{
		{Root: NotifyRoot, Name: NotifyAddName, Options: options, Handler: makeHandler(app.NotifyActionAdd), Public: true},
		{Root: NotifyRoot, Name: NotifyRemoveName, Options: options, Handler: makeHandler(app.NotifyActionRemove), Public: true},
	}
}
