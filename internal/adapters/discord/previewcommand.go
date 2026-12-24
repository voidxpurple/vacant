package discord

import (
	"context"
	"fmt"
	"strings"

	"vacant/internal/app"
)

const (
	PreviewName = "preview"

	MessagePreviewDescription = "command.preview.description"
	MessagePreviewDone        = "command.preview.done"
)

func NewPreviewCommand(preview *app.PreviewPost) Command {
	return Command{
		Name: PreviewName,
		Handler: func(ctx context.Context, _ Call) (Reply, error) {
			post, err := preview.Run(ctx)
			if err != nil {
				return Reply{}, fmt.Errorf("preview the sample post: %w", err)
			}
			return Reply{Key: MessagePreviewDone, Layout: true, Values: map[string]string{
				"title": post.Title,
				"tags":  strings.Join(post.Tags, listSeparator),
				"body":  post.Body,
			}}, nil
		},
	}
}
