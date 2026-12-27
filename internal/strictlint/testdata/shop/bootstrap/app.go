// Package bootstrap declares the API.
package bootstrap

import (
	orbel "github.com/orbelhq/go-framework/v3"
	_ "modernc.org/sqlite"

	"shop/database/seeds"
)

// configure adds what the project needs.
func configure(app *orbel.App) {
	app.Seeds(seeds.Users)
	app.DB().Exec("DELETE FROM users") // want: app.DB().Exec opens the tables here
}
