// Package bootstrap declares the API: what the project adds to it in app.go, and its domains in domains_gen.go, which
// go generate writes.
package bootstrap

import (
	orbel "github.com/orbelhq/go-framework/v3"
	_ "modernc.org/sqlite" // the driver of sqlite:
)

//go:generate go run github.com/orbelhq/go-framework/v3/cmd/domains ..

// configure opens the versions of the API.
func configure(app *orbel.App) {
	app.Versions(1)
}
