package users

import (
	"net/http"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/store"
)

// Owner is a middleware: it answers requests, so it opens no table.
func Owner(app *orbel.App, next http.Handler) http.Handler {
	_ = store.NewTable[User](app.Storage()) // want: opens the tables here

	return next
}
