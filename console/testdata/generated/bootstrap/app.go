// Package bootstrap declares the API: what every domain shares in app.go, and the domains of each version in routes.go.
package bootstrap

import (
	orbel "github.com/orbelhq/go-framework/v2"
	_ "modernc.org/sqlite" // the driver of sqlite:
)

// API declares the API.
func API(app *orbel.App) {
	routes(app)
}
