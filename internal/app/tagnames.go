package app

import (
	"fmt"
	"maps"
	"strings"

	"vacant/internal/domain"
)

type TagNames struct {
	messages Messages
}

func AreaTagKey(area domain.Area) string { return "post.tag.area." + string(area) }

func WorkModelTagKey(workModel domain.WorkModel) string {
	return "post.tag.work_model." + string(workModel)
}

func ContractTagKey(contract domain.ContractType) string {
	return "post.tag.contract." + string(contract)
}

func TagMessageKeys() []string {
	var keys []string
	for _, area := range domain.Areas() {
		keys = append(keys, AreaTagKey(area))
	}
	for _, workModel := range domain.WorkModels() {
		keys = append(keys, WorkModelTagKey(workModel))
	}
	for _, contract := range domain.ContractTypes() {
		keys = append(keys, ContractTagKey(contract))
	}
	return keys
}

func NewTagNames(messages Messages) (TagNames, error) {
	for _, key := range TagMessageKeys() {
		if strings.TrimSpace(messages[key]) == "" {
			return TagNames{}, fmt.Errorf("%w: %s", ErrMissingMessage, key)
		}
	}
	return TagNames{messages: maps.Clone(messages)}, nil
}

func (n TagNames) Of(job domain.Job) []string {
	tags := []string{n.messages[AreaTagKey(job.Area())]}
	if wm := job.WorkModel(); wm != "" {
		tags = append(tags, n.messages[WorkModelTagKey(wm)])
	}
	if ct := job.ContractType(); ct != "" {
		tags = append(tags, n.messages[ContractTagKey(ct)])
	}
	return tags
}

func (n TagNames) Tags(emoji TagEmoji) []ForumTag {
	keys := TagMessageKeys()
	tags := make([]ForumTag, len(keys))
	for i, key := range keys {
		tags[i] = ForumTag{Name: n.messages[key], Emoji: emoji.Of(key)}
	}
	return tags
}

func (n TagNames) All() []string {
	keys := TagMessageKeys()
	names := make([]string, len(keys))
	for i, key := range keys {
		names[i] = n.messages[key]
	}
	return names
}
