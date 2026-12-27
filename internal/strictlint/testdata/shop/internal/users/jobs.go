package users

import orbel "github.com/orbelhq/go-framework/v3"

// Jobs builds the service, and opens nothing.
func Jobs(app *orbel.App) *Service {
	_ = app.Storage().Connection(nil) // want: opens the tables here

	return NewService(app.Storage())
}
