package servers_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v3/database"
)

// migrations writes the files in a new folder, and gives the folder.
func migrations(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()

	var errs []error
	for name, content := range files {
		errs = append(errs, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}

	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}

	return dir
}

func TestTheMigrationsApplyOnce(t *testing.T) {
	db := server(t)
	dir := migrations(t, map[string]string{"0001_create_items.sql": createProducts[db.Dialect.Name()]})
	first, firstErr := database.Migrate(t.Context(), db, dir)
	second, secondErr := database.Migrate(t.Context(), db, dir)

	if got := []any{len(first), firstErr, len(second), secondErr}; !reflect.DeepEqual(got, []any{1, nil, 0, nil}) {
		t.Errorf("applied, error, then applied, error = %v, want 0001 applied once", got)
	}
}

func TestFourRunsAtOnceApplyEachFileOnce(t *testing.T) {
	dialect := server(t).Dialect
	dir := migrations(t, map[string]string{
		"0001_create_products.sql": createProducts[dialect.Name()],
		"0002_create_reviews.sql":  createReviews[dialect.Name()],
	})

	applied, err := migrateAtOnce(t, dir, 4)
	if want := []string{"0001_create_products.sql", "0002_create_reviews.sql"}; !slices.Equal(applied, want) ||
		err != nil {
		t.Errorf("the runs applied %v, with %v, want each file once and no error", applied, err)
	}
}

// indexOnline makes an index while the writes go on, and indexes counts the ones that are whole.
var (
	indexOnline = map[string]string{
		"postgres": "-- orbel:no-transaction\nCREATE INDEX CONCURRENTLY products_by_name ON products (name)",
		"mysql":    "-- orbel:no-transaction\nCREATE INDEX products_by_name ON products (name) LOCK = NONE",
	}
	indexes = map[string]string{
		"postgres": "SELECT COUNT(*) FROM pg_index WHERE indisvalid AND indexrelid = 'products_by_name'::regclass",
		"mysql": "SELECT COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE() " +
			"AND INDEX_NAME = 'products_by_name'",
	}
)

func TestRunsAtOnceMakeOneWholeIndex(t *testing.T) {
	db := serverDB(t)
	name := db.Dialect.Name()
	dir := migrations(t, map[string]string{
		"0001_index.sql": indexOnline[name], "0002_note.sql": "ALTER TABLE products ADD COLUMN note INTEGER",
	})
	applied, err := migrateAtOnce(t, dir, 8)

	var made int

	countErr := db.QueryRowContext(t.Context(), indexes[name]).Scan(&made)
	if err := errors.Join(err, countErr); err != nil || len(applied) != 2 || made != 1 {
		t.Errorf("applied %v, %d whole index, %v, want each file once", applied, made, err)
	}
}

// migrateAtOnce runs MigrateURL on DATABASE_URL that many times at once, and gives the names that they applied, in
// name order, and their errors.
func migrateAtOnce(t *testing.T, dir string, count int) ([]string, error) {
	t.Helper()

	runs := make([][]string, count)
	errs := make([]error, count)

	var group sync.WaitGroup
	for i := range runs {
		group.Go(func() { runs[i], errs[i] = database.MigrateURL(t.Context(), os.Getenv("DATABASE_URL"), dir) })
	}

	group.Wait()

	return slices.Sorted(slices.Values(slices.Concat(runs...))), errors.Join(errs...)
}

func TestAFailingMigrationIsNotRecorded(t *testing.T) {
	db := server(t)
	dir := migrations(t, map[string]string{
		"0001_create_items.sql": createProducts[db.Dialect.Name()],
		"0002_broken.sql":       "CREATE TABLE half_done (id INTEGER);\nINSERT INTO nowhere VALUES (1);\n",
	})
	_, migrateErr := database.Migrate(t.Context(), db, dir)
	status, statusErr := database.Status(t.Context(), db, dir)

	// MySQL commits a CREATE at once, even in a transaction: the error says so. 0001 is applied, 0002 pending.
	committed := strings.Contains(fmt.Sprint(migrateErr), "MySQL committed")
	got := []any{migrateErr != nil, committed, statusErr, applied(status)}
	if want := []any{true, db.Dialect == database.MySQL, nil, []bool{true, false}}; !reflect.DeepEqual(got, want) {
		t.Errorf("failed, MySQL committed, Status error, applied = %v, want %v (%v)", got, want, migrateErr)
	}
}

// applied tells for each migration whether it is applied.
func applied(status []database.Migration) []bool {
	done := make([]bool, 0, len(status))
	for _, migration := range status {
		done = append(done, migration.AppliedAt != nil)
	}

	return done
}

func TestAMigrationGivesUpOnATableThatALongTransactionHolds(t *testing.T) {
	const addNote = "ALTER TABLE products ADD COLUMN note INTEGER"

	t.Run("in a transaction", givesUp(addNote))
	t.Run("out of a transaction", givesUp("-- orbel:no-transaction\n"+addNote))
}

// givesUp fails the test unless the statements stop after 5 seconds behind a transaction that holds their table.
func givesUp(statements string) func(*testing.T) {
	return func(t *testing.T) {
		db := serverDB(t)
		execute(t, begin(t, db), "INSERT INTO products (name) VALUES ('Jazz')")

		dir := migrations(t, map[string]string{"0001_add_note.sql": statements})
		start := time.Now()
		applied, err := database.Migrate(t.Context(), db, dir)

		if waited := time.Since(start); !db.IsBusy(err) || len(applied) != 0 || waited.Round(time.Second) != 5*time.Second {
			t.Errorf("Migrate = %v, %v after %s, want a busy database after 5s", applied, err, waited)
		}
	}
}

func TestOnlyPostgreSQLWaitsForALongTransactionToMakeAnIndexOnline(t *testing.T) {
	db := serverDB(t)
	long := begin(t, db)
	execute(t, long, "INSERT INTO products (name) VALUES ('Jazz')")
	time.AfterFunc(6*time.Second, func() { _ = long.Rollback() })

	dir := migrations(t, map[string]string{"0001_index.sql": indexOnline[db.Dialect.Name()]})
	_, err := database.Migrate(t.Context(), db, dir)

	if isMade := err == nil; isMade != (db.Dialect == database.Postgres) {
		t.Errorf("Migrate behind a transaction of 6 seconds = %v, want the index on PostgreSQL only", err)
	}
}
