package config

import (
	"fmt"
	"strconv"
)

const (
	envDiscordToken   = "DISCORD_TOKEN"
	envForumChannelID = "DISCORD_FORUM_CHANNEL_ID"
	envApplicationID  = "DISCORD_APPLICATION_ID"
)

type Config struct {
	DiscordToken   Secret
	ForumChannelID uint64
	ApplicationID  uint64
}

type VariableError struct {
	Name string
	// why: no wrapped cause, because a parse error repeats the raw value
	Reason string
}

func (e *VariableError) Error() string {
	return fmt.Sprintf("config: variable %s %s", e.Name, e.Reason)
}

func requiredID(lookup func(string) (string, bool), name string) (uint64, error) {
	raw, ok := lookup(name)
	if !ok || raw == "" {
		return 0, &VariableError{Name: name, Reason: "is required but missing"}
	}
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return 0, &VariableError{Name: name, Reason: "must be a Discord id, a positive integer"}
	}
	return id, nil
}

func Load(lookup func(string) (string, bool)) (Config, error) {
	token, ok := lookup(envDiscordToken)
	if !ok || token == "" {
		return Config{}, &VariableError{
			Name: envDiscordToken, Reason: "is required but missing"}
	}

	forumChannelID, err := requiredID(lookup, envForumChannelID)
	if err != nil {
		return Config{}, err
	}
	applicationID, err := requiredID(lookup, envApplicationID)
	if err != nil {
		return Config{}, err
	}

	return Config{
		DiscordToken:   NewSecret(token),
		ForumChannelID: forumChannelID,
		ApplicationID:  applicationID,
	}, nil
}
