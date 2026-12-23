package console

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/database"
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

// databaseURL is the DATABASE_URL of the project.
func databaseURL() (string, error) {
	cfg, err := orbel.LoadConfig(".env")

	return cfg.DatabaseURL, err
}

// runMigrate reads the settings alone: the API may need the tables that the migrations create to start.
func runMigrate(ctx context.Context, _ *cli) (result, error) {
	url, err := databaseURL()
	if err != nil {
		return nil, err
	}

	return migratedOf(database.MigrateURL(ctx, url, migrations))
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
		rows = append(rows, []string{migration.Name, *cmp.Or(migration.AppliedAt, new("pending"))})
	}

	return table(rows)
}

func runMigrateStatus(ctx context.Context, _ *cli) (result, error) {
	url, err := databaseURL()
	if err != nil {
		return nil, err
	}

	db, err := database.Open(ctx, url)
	if err != nil {
		return nil, err
	}

	status, err := database.Status(ctx, db, migrations)
	if err := errors.Join(err, db.Close()); err != nil {
		return nil, err
	}

	return migrationStatus{Migrations: status}, nil
}

func runMakeMigration(_ context.Context, c *cli) (result, error) {
	if len(c.args) == 0 {
		return nil, usage("usage: orbel make migration <name>, such as create_posts")
	}

	if c.args[0] == "idempotency" {
		return makeKeysMigration()
	}

	file, err := database.NewMigration(migrations, c.args[0])
	if err != nil {
		return nil, err
	}

	return changed{Files: []string{file}}, nil
}

// keysMigration is the name of the migration of the table that the Idempotent routes need.
const keysMigration = "create_idempotency_keys"

// makeKeysMigration writes that migration, once: a second one would create the same table, and fail.
func makeKeysMigration() (result, error) {
	if found, _ := filepath.Glob(migrations + "/*_" + keysMigration + ".sql"); len(found) > 0 {
		return nil, fmt.Errorf("%s exists already: nothing was written", found[0])
	}

	dialect, err := projectDialect()
	if err != nil {
		return nil, err
	}

	file, err := database.WriteMigration(migrations, keysMigration, keysTable(dialect))
	if err != nil {
		return nil, err
	}

	return changed{Files: []string{file}, Next: migrateNext}, nil
}

// keysTable is the SQL of the table idempotency_keys, with its index. On MySQL, a TEXT ends at 64 KB, and a file holds
// one statement, as each commits at once.
func keysTable(dialect database.Dialect) string {
	const columns = "CREATE TABLE idempotency_keys (\n    id VARCHAR(64) PRIMARY KEY,\n" +
		"    fingerprint VARCHAR(64) NOT NULL,\n    owner VARCHAR(32) NOT NULL,\n" +
		"    expires_at BIGINT NOT NULL,\n    response "

	if dialect == database.MySQL {
		return columns + "MEDIUMTEXT NOT NULL,\n    INDEX idempotency_keys_expires_at (expires_at)\n);\n"
	}

	return columns + "TEXT NOT NULL\n);\nCREATE INDEX idempotency_keys_expires_at ON idempotency_keys (expires_at);\n"
}
