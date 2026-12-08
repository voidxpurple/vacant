package config

import (
	"fmt"
	"strconv"
)

const (
	envDiscordToken  = "DISCORD_TOKEN"
	envRequireSalary = "REQUIRE_SALARY"
)

type Config struct {
	DiscordToken  Secret
	RequireSalary bool
}

type VariableError struct {
	Name string
	// why: no wrapped cause, because a parse error repeats the raw value
	Reason string
}

func (e *VariableError) Error() string {
	return fmt.Sprintf("config: variable %s %s", e.Name, e.Reason)
}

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
				Name: envRequireSalary, Reason: "must be a boolean"}
		}
		requireSalary = v
	}

	return Config{
		DiscordToken:  NewSecret(token),
		RequireSalary: requireSalary,
	}, nil
}
