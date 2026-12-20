package console

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"text/tabwriter"

	"github.com/orbelhq/go-framework/database"
)

// migrations is the folder of the .sql migrations of a project.
const migrations = "database/migrations"

func runMigrate(ctx context.Context, c *Console) int {
	if c.app.DB == nil {
		return c.noDatabase()
	}

	applied, err := migrate(ctx, c)

	if c.json && err == nil {
		return c.print(map[string][]string{"applied": applied})
	}

	for _, name := range applied {
		c.line("Applied: %s", name)
	}

	if err != nil {
		c.line("%v", err)

		return 1
	}

	if len(applied) == 0 {
		c.line("Nothing to migrate.")
	}

	return 0
}

// migrate applies the migrations on a connection that allows several statements in a query, as a migration file
// holds, and closes it.
func migrate(ctx context.Context, c *Console) ([]string, error) {
	db, dialect, err := database.OpenForMigrations(c.app.Env.Get("DATABASE_URL", ""))

	if err != nil {
		return nil, err
	}

	applied, err := database.Migrate(ctx, db, dialect, migrations)

	return applied, errors.Join(err, db.Close())
}

func runMigrateStatus(ctx context.Context, c *Console) int {
	if c.app.DB == nil {
		return c.noDatabase()
	}

	status, err := database.Status(ctx, c.app.DB, migrations)

	if err != nil {
		c.line("%v", err)

		return 1
	}

	if c.json {
		return c.print(map[string][]database.Migration{"migrations": status})
	}

	table := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "MIGRATION\tAPPLIED AT")

	for _, migration := range status {
		fmt.Fprintf(table, "%s\t%s\n", migration.Name, cmp.Or(migration.AppliedAt, "pending"))
	}

	_ = table.Flush()

	return 0
}

func runMakeMigration(_ context.Context, c *Console) int {
	if len(c.args) < 2 {
		c.line("Usage: orbel make:migration <name>, such as create_posts")

		return 2
	}

	file, err := database.Create(migrations, c.args[1])

	if err != nil {
		c.line("%v", err)

		return 1
	}

	if c.json {
		return c.print(map[string]string{"created": file})
	}

	c.line("Created: %s", file)

	return 0
}

func (c *Console) noDatabase() int {
	c.line("No database: set DATABASE_URL in .env, such as sqlite:storage/database.sqlite.")

	return 1
}
