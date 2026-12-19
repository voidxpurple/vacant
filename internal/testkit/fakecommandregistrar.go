package testkit

import "context"

type RegisteredCommands struct {
	Locale  string
	GuildID string
}

type FakeCommandRegistrar struct {
	calls []RegisteredCommands
	err   error
}

func NewFakeCommandRegistrar() *FakeCommandRegistrar { return &FakeCommandRegistrar{} }

func (r *FakeCommandRegistrar) FailWith(err error) { r.err = err }

func (r *FakeCommandRegistrar) Register(_ context.Context, locale, guildID string) error {
	r.calls = append(r.calls, RegisteredCommands{Locale: locale, GuildID: guildID})
	return r.err
}

func (r *FakeCommandRegistrar) Calls() []RegisteredCommands {
	return append([]RegisteredCommands(nil), r.calls...)
}
