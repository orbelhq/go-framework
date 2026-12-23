// Package bootstrap declares the API: its middlewares, the domains of each version, and the seeds.
package bootstrap

import (
	orbel "github.com/orbelhq/go-framework/v2"
	_ "modernc.org/sqlite" // the driver of sqlite:
)

// API declares the API.
func API(app *orbel.App) {
	app.Version(1)
}
