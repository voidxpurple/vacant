package config

import (
	"fmt"
	"strconv"
)

const (
	envDiscordToken        = "DISCORD_TOKEN"
	envGoneAfterMissedRuns = "GONE_AFTER_MISSED_RUNS"
	envDatabasePath        = "DATABASE_PATH"

	defaultGoneAfterMissedRuns = 3
	defaultDatabasePath        = "vacant.db"
)

type Config struct {
	DiscordToken        Secret
	DatabasePath        string
	GoneAfterMissedRuns int
}

type VariableError struct {
	Name string
	// why: no wrapped cause, because a parse error repeats the raw value
	Reason string
}

func (e *VariableError) Error() string {
	return fmt.Sprintf("config: variable %s %s", e.Name, e.Reason)
}

func RemovedVariables(lookup func(string) (string, bool)) []string {
	var set []string
	for _, name := range []string{
		"DISCORD_APPLICATION_ID",
		"DISCORD_FORUM_CHANNEL_ID",
		"DISCORD_NOTIFY_ROLES",
		"MESSAGE_LOCALE",
	} {
		if value, ok := lookup(name); ok || value != "" {
			set = append(set, name)
		}
	}
	return set
}

func goneAfterMissedRuns(lookup func(string) (string, bool)) (int, error) {
	raw, ok := lookup(envGoneAfterMissedRuns)
	if !ok || raw == "" {
		return defaultGoneAfterMissedRuns, nil
	}
	runs, err := strconv.Atoi(raw)
	if err != nil || runs < 1 {
		return 0, &VariableError{Name: envGoneAfterMissedRuns, Reason: "must be an integer of at least 1"}
	}
	return runs, nil
}

func Load(lookup func(string) (string, bool)) (Config, error) {
	token, ok := lookup(envDiscordToken)
	if !ok || token == "" {
		return Config{}, &VariableError{
			Name: envDiscordToken, Reason: "is required but missing"}
	}
	runs, err := goneAfterMissedRuns(lookup)
	if err != nil {
		return Config{}, err
	}
	path := defaultDatabasePath
	if raw, ok := lookup(envDatabasePath); ok && raw != "" {
		path = raw
	}
	return Config{
		DiscordToken:        NewSecret(token),
		DatabasePath:        path,
		GoneAfterMissedRuns: runs,
	}, nil
}
