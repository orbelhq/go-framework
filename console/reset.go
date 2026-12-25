package console

import (
	"context"
	"errors"
	"fmt"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/database"
)

// reset is the result of orbel db reset: the migrations applied to the erased database.
type reset struct {
	Applied []string `json:"applied"`
}

func (r reset) text() string {
	return lines("Erased the database.") + migrated(r).text()
}

// runReset reads the settings alone, as runMigrate does. It asks nothing, so that it does the same in a script: APP_ENV
// alone, production by default, protects the database of a server.
func runReset(ctx context.Context, _ *cli) (result, error) {
	cfg, err := orbel.LoadConfig(".env")
	if err != nil {
		return nil, err
	}

	if !cfg.IsDevelopment() {
		return nil, fmt.Errorf("orbel db reset erases the whole database: "+
			"it runs with APP_ENV=local, development or testing only, not %q", cfg.Environment)
	}

	if err := erase(ctx, cfg.DatabaseURL); err != nil {
		return nil, err
	}

	applied, err := database.MigrateURL(ctx, cfg.DatabaseURL, migrations)

	return reset{Applied: append([]string{}, applied...)}, err
}

// erase opens the database of the URL to erase it, then closes it: the migrations open it afresh.
func erase(ctx context.Context, url string) error {
	db, err := database.OpenForMigrations(ctx, url)
	if err != nil {
		return err
	}

	return errors.Join(database.Erase(ctx, db), db.Close())
}
