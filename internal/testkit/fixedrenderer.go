package testkit

import (
	"context"

	"vacant/internal/app"
)

func FixedRenderer(renderer app.PostRenderer) app.RendererSource {
	return func(context.Context) (app.PostRenderer, error) {
		return renderer, nil
	}
}
