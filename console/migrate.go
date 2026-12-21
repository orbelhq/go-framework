package console

import (
	"cmp"
	"context"

	"github.com/orbelhq/go-framework/database"
)

// migrations is the folder of the .sql migrations of a project.
const migrations = "database/migrations"

func runMigrate(ctx context.Context, c *cli) int {
	if c.app.DB() == nil {
		return c.noDatabase()
	}

	applied, err := database.MigrateURL(ctx, c.app.Config().DatabaseURL, migrations)
	if err != nil {
		c.listApplied(applied)
		c.line("%v", err)

		return 1
	}

	if c.json {
		return c.print(map[string][]string{"applied": applied})
	}

	if len(applied) == 0 {
		c.line("Nothing to migrate.")
	}

	c.listApplied(applied)

	return 0
}

// listApplied shows the migrations that were applied.
func (c *cli) listApplied(applied []string) {
	for _, name := range applied {
		c.line("Applied: %s", name)
	}
}

func runMigrateStatus(ctx context.Context, c *cli) int {
	if c.app.DB() == nil {
		return c.noDatabase()
	}

	status, err := database.Status(ctx, c.app.DB(), migrations)
	if err != nil {
		c.line("%v", err)

		return 1
	}

	if c.json {
		return c.print(map[string][]database.Migration{"migrations": status})
	}

	rows := [][]string{{"MIGRATION", "APPLIED AT"}}

	for _, migration := range status {
		rows = append(rows, []string{migration.Name, cmp.Or(migration.AppliedAt, "pending")})
	}

	c.table(rows)

	return 0
}

func runMakeMigration(_ context.Context, c *cli) int {
	if len(c.args) == 0 {
		c.line("Usage: orbel make migration <name>, such as create_posts")

		return 2
	}

	file, err := database.NewMigration(migrations, c.args[0])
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

func (c *cli) noDatabase() int {
	c.line("No database: set DATABASE_URL in .env, such as sqlite:storage/database.sqlite.")

	return 1
}
