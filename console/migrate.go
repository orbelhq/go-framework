package console

import (
	"cmp"
	"context"
	"errors"

	"github.com/orbelhq/go-framework/database"
)

// migrations is the folder of the .sql migrations of a project.
const migrations = "database/migrations"

// migrated is the result of orbel migrate: the migrations applied, before the one that failed if any.
type migrated struct {
	Applied []string `json:"applied"`
}

func (m migrated) text() string {
	if len(m.Applied) == 0 {
		return lines("Nothing to migrate.")
	}

	applied := make([]string, len(m.Applied))

	for i, name := range m.Applied {
		applied[i] = "Applied: " + name
	}

	return lines(applied...)
}

func runMigrate(ctx context.Context, c *cli) (result, error) {
	if c.app.DB() == nil {
		return nil, errNoDatabase
	}

	return migratedOf(database.MigrateURL(ctx, c.app.Config().DatabaseURL, migrations))
}

// migratedOf is the result of the migrations applied, and the error of the one that failed: the error alone when
// none was applied.
func migratedOf(applied []string, err error) (result, error) {
	if err != nil && len(applied) == 0 {
		return nil, err
	}

	return migrated{Applied: applied}, err
}

// migrationStatus is the result of orbel migrate status.
type migrationStatus struct {
	Migrations []database.Migration `json:"migrations"`
}

func (m migrationStatus) text() string {
	rows := [][]string{{"MIGRATION", "APPLIED AT"}}

	for _, migration := range m.Migrations {
		rows = append(rows, []string{migration.Name, cmp.Or(migration.AppliedAt, "pending")})
	}

	return table(rows)
}

func runMigrateStatus(ctx context.Context, c *cli) (result, error) {
	if c.app.DB() == nil {
		return nil, errNoDatabase
	}

	status, err := database.Status(ctx, c.app.DB(), migrations)
	if err != nil {
		return nil, err
	}

	return migrationStatus{Migrations: status}, nil
}

// created is the result of a command that creates one file.
type created struct {
	Created string `json:"created"`
}

func (c created) text() string {
	return lines("Created: " + c.Created)
}

func runMakeMigration(_ context.Context, c *cli) (result, error) {
	if len(c.args) == 0 {
		return nil, usage("usage: orbel make migration <name>, such as create_posts")
	}

	file, err := database.NewMigration(migrations, c.args[0])
	if err != nil {
		return nil, err
	}

	return created{Created: file}, nil
}

// errNoDatabase is the error of a command that needs DATABASE_URL.
var errNoDatabase = errors.New("no database: set DATABASE_URL in .env, such as sqlite:storage/database.sqlite")
