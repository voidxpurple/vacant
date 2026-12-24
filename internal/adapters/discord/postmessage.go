package discord

import "github.com/disgoorg/disgo/discord"

const layoutPostFlags = discord.MessageFlagIsComponentsV2 | discord.MessageFlagSuppressEmbeds

func layoutPostCreate(body string) discord.MessageCreate {
	none := noMentions()
	return discord.MessageCreate{
		Components:      layoutPostComponents(body),
		AllowedMentions: &none,
		Flags:           layoutPostFlags,
	}
}

func layoutPostUpdate(body string) discord.MessageUpdate {
	none, flags, components := noMentions(), layoutPostFlags, layoutPostComponents(body)
	return discord.MessageUpdate{Components: &components, AllowedMentions: &none, Flags: &flags}
}

func classicPostUpdate(body string) discord.MessageUpdate {
	none, flags := noMentions(), discord.MessageFlagSuppressEmbeds
	return discord.MessageUpdate{Content: &body, AllowedMentions: &none, Flags: &flags}
}

func layoutPostComponents(body string) []discord.LayoutComponent {
	return []discord.LayoutComponent{discord.NewTextDisplay(body)}
}
