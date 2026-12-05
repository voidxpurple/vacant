package config

import (
	"fmt"
	"strconv"
)

const (
	envDiscordToken  = "DISCORD_TOKEN"
	envRequireSalary = "REQUIRE_SALARY"
)

// Config holds the settings read from the environment (R-016).
type Config struct {
	DiscordToken  Secret
	RequireSalary bool
}

// VariableError reports a missing or invalid environment variable. It
// names the variable and never carries a value.
type VariableError struct {
	Name   string
	Reason string
	Err    error
}

func (e *VariableError) Error() string {
	msg := fmt.Sprintf("config: variable %s %s", e.Name, e.Reason)
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *VariableError) Unwrap() error { return e.Err }

// Load reads and validates the settings through lookup, which has the
// signature of os.LookupEnv. It fails on the first missing or invalid
// variable and names it; it never includes a value in the error.
func Load(lookup func(string) (string, bool)) (Config, error) {
	token, ok := lookup(envDiscordToken)
	if !ok || token == "" {
		return Config{}, &VariableError{
			Name: envDiscordToken, Reason: "is required but missing"}
	}

	requireSalary := true
	if raw, ok := lookup(envRequireSalary); ok && raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, &VariableError{
				Name: envRequireSalary, Reason: "must be a boolean", Err: err}
		}
		requireSalary = v
	}

	return Config{
		DiscordToken:  NewSecret(token),
		RequireSalary: requireSalary,
	}, nil
}
