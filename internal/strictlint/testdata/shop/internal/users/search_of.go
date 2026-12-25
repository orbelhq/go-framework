package users

import (
	"context"

	orbel "github.com/orbelhq/go-framework/v2"
)

type searchOf struct{ *Search }

func (s searchOf) Find(ctx context.Context, _ int) (User, error) { return s.first(ctx) }

// NewSearchOf takes the application.
func NewSearchOf(app *orbel.App) searchOf { return searchOf{NewSearch(app.Storage())} }
