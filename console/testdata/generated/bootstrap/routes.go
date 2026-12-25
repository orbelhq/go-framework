package bootstrap

import (
	orbel "github.com/orbelhq/go-framework/v3"
)

// routes lists the domains of each version.
func routes(app *orbel.App) {
	app.Version(1)
}
