// Package bootstrap declares the API.
package bootstrap

import (
	orbel "github.com/orbelhq/go-framework/v2"
	_ "modernc.org/sqlite"

	"shop/database/seeds"
	"shop/internal/orders"
	"shop/internal/users"
)

// API lists the domains.
func API(app *orbel.App) {
	app.Seeds(seeds.Users)
	app.Version(1, users.Routes(app), orders.Module(app))
	app.DB().Exec("DELETE FROM users") // want: app.DB().Exec opens the tables here
}
