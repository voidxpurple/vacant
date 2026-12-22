package discord

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/disgoorg/disgo/discord"

	"vacant/internal/app"
)

const (
	SetupName = "setup"

	OptionForum  = "forum"
	OptionLocale = "locale"

	MessageSetupDescription  = "command.setup.description"
	MessageSetupDone         = "command.setup.done"
	MessageSetupDoneExtra    = "command.setup.done_extra"
	MessageSetupMissing      = "command.setup.missing"
	MessageSetupTooMany      = "command.setup.too_many"
	MessageSetupNotForum     = "command.setup.not_forum"
	MessageSetupForumRefused = "command.setup.forum_refused"
	MessageSetupOtherGuild   = "command.setup.other_guild"

	MessageSetupTagCollision = "command.setup.tag_collision"

	MessageSetupCommandsFailed = "command.setup.commands_failed"

	MessageSetupReasonCommunity = "command.setup.reason_community"
	MessageSetupNeeded          = "command.setup.needed"
	MessageSetupLogMissing      = "command.setup.log_missing"
	MessageSetupLogRefused      = "command.setup.log_refused"
)

const listSeparator = ", "

type CommandRegistrar interface {
	Register(ctx context.Context, locale, guildID string) error
}

func NewSetupCommand(setup *app.SetupForum, registrar CommandRegistrar) Command {
	return Command{
		Name: SetupName,
		Options: []Option{
			{Name: OptionForum, ChannelTypes: []discord.ChannelType{discord.ChannelTypeGuildForum}},
			{Name: OptionLocale, Choices: []string{app.LocalePortuguese, app.LocaleEnglish}},
		},
		Handler: func(ctx context.Context, call Call) (Reply, error) {
			request := app.SetupRequest{
				GuildID: call.GuildID,
				ForumID: call.Options[OptionForum],
				Locale:  call.Options[OptionLocale],
			}
			report, err := setup.Run(ctx, request)
			var tooMany *app.TooManyTagsError
			var refused *app.ForumRefusedError
			var collision *app.TagNameCollisionError
			switch {
			case errors.As(err, &collision):
				return Reply{Key: MessageSetupTagCollision, Values: map[string]string{
					"tags": strings.Join(collision.Names, listSeparator),
				}}, nil
			case errors.As(err, &tooMany):
				return Reply{Key: MessageSetupTooMany, Values: map[string]string{
					"extra": strings.Join(tooMany.Extra, listSeparator),
				}}, nil
			case errors.Is(err, ErrNotAForum):
				return Reply{Key: MessageSetupNotForum}, nil
			case errors.Is(err, app.ErrOtherGuild):
				return Reply{Key: MessageSetupOtherGuild}, nil
			case errors.As(err, &refused):
				return forumRefusedReply(refused), nil
			case err != nil:
				return Reply{}, fmt.Errorf("set up the forum: %w", err)
			case len(report.Missing) > 0:
				return Reply{Key: MessageSetupMissing, Values: map[string]string{
					"permissions": strings.Join(report.Missing, listSeparator),
				}}, nil
			}
			var reply Reply
			if failed, ok := registrationFailure(registrar.Register(ctx, report.Locale, call.GuildID)); ok {
				reply = failed
			} else {
				values := map[string]string{
					"created": strconv.Itoa(len(report.Tags.Created)),
					"total":   strconv.Itoa(report.Tags.Wanted),
				}
				if len(report.Tags.Extra) > 0 {
					values["extra"] = strings.Join(report.Tags.Extra, listSeparator)
					reply = Reply{Key: MessageSetupDoneExtra, Values: values}
				} else {
					reply = Reply{Key: MessageSetupDone, Values: values}
				}
			}
			reply.Extra = logNotes(report)
			return reply, nil
		},
	}
}

func logNotes(report app.SetupReport) []Reply {
	if len(report.LogMissing) > 0 {
		return []Reply{{
			Key:    MessageSetupLogMissing,
			Values: map[string]string{"permissions": strings.Join(report.LogMissing, listSeparator)},
		}}
	}
	if report.LogRefused != "" {
		return []Reply{{
			Key:    MessageSetupLogRefused,
			Values: map[string]string{"error": report.LogRefused},
		}}
	}
	return nil
}

func registrationFailure(err error) (Reply, bool) {
	if err == nil {
		return Reply{}, false
	}
	return Reply{Key: MessageSetupCommandsFailed, Values: map[string]string{"error": err.Error()}}, true
}

func forumRefusedReply(refused *app.ForumRefusedError) Reply {
	if refused.NotCommunity {
		return Reply{Key: MessageSetupForumRefused, Localized: map[string]string{"reason": MessageSetupReasonCommunity}}
	}
	return Reply{Key: MessageSetupForumRefused, Values: map[string]string{
		"reason": fmt.Sprintf("%d %s", refused.Code, refused.Message),
	}}
}

func RequireSetup(reader app.SetupReader, command Command) Command {
	inner := command.Handler
	command.Handler = func(ctx context.Context, call Call) (Reply, error) {
		record, found, err := reader.ReadSetup(ctx)
		if err != nil {
			return Reply{}, fmt.Errorf("read the setup record: %w", err)
		}
		if !found || record == (app.SetupRecord{}) {
			return Reply{Key: MessageSetupNeeded}, nil
		}
		return inner(ctx, call)
	}
	if command.ComponentHandler != nil {
		innerComp := command.ComponentHandler
		command.ComponentHandler = func(ctx context.Context, call ComponentCall) (Reply, error) {
			record, found, err := reader.ReadSetup(ctx)
			if err != nil {
				return Reply{}, fmt.Errorf("read the setup record: %w", err)
			}
			if !found || record == (app.SetupRecord{}) {
				return Reply{Key: MessageSetupNeeded}, nil
			}
			return innerComp(ctx, call)
		}
	}
	return command
}
