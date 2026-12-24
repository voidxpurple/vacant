package config

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	envDiscordToken        = "DISCORD_TOKEN"
	envGoneAfterMissedRuns = "GONE_AFTER_MISSED_RUNS"
	envDatabasePath        = "DATABASE_PATH"
	envB2KeyID             = "B2_KEY_ID"
	envB2App               = "B2_APPLICATION_KEY"
	envB2Bucket            = "B2_BUCKET"

	defaultGoneAfterMissedRuns = 3
	defaultDatabasePath        = "vacant.db"
)

type Config struct {
	DiscordToken        Secret
	DatabasePath        string
	GoneAfterMissedRuns int
	B2KeyID             Secret
	B2ApplicationKey    Secret
	B2Bucket            string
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
	b2KeyID, b2AppKey, b2Bucket, err := loadB2(lookup)
	if err != nil {
		return Config{}, err
	}
	return Config{
		DiscordToken:        NewSecret(token),
		DatabasePath:        path,
		GoneAfterMissedRuns: runs,
		B2KeyID:             b2KeyID,
		B2ApplicationKey:    b2AppKey,
		B2Bucket:            b2Bucket,
	}, nil
}

func loadB2(lookup func(string) (string, bool)) (Secret, Secret, string, error) {
	fields := []struct {
		name  string
		value string
	}{
		{name: envB2KeyID},
		{name: envB2App},
		{name: envB2Bucket},
	}
	var setCount int
	var missing []string
	for i := range fields {
		v, ok := lookup(fields[i].name)
		if ok && v != "" {
			fields[i].value = v
			setCount++
		} else {
			missing = append(missing, fields[i].name)
		}
	}
	if setCount == 0 {
		return Secret{}, Secret{}, "", nil
	}
	if len(missing) > 0 {
		return Secret{}, Secret{}, "", &VariableError{
			Name:   strings.Join(missing, ", "),
			Reason: "required when B2 backup is configured",
		}
	}
	return NewSecret(fields[0].value), NewSecret(fields[1].value), fields[2].value, nil
}
