package servers_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
)

// createSessions is the migration that orbel.DatabaseSessions documents.
const createSessions = `CREATE TABLE sessions (
	id VARCHAR(64) PRIMARY KEY, content TEXT NOT NULL, expires_at BIGINT NOT NULL
);
CREATE INDEX sessions_expires_at ON sessions (expires_at);
`

// inProject runs the test in a project with this migration. DATABASE_URL names the database orbel, and
// the one of its tests is orbel_test, which it creates the first time.
func inProject(t *testing.T, migration string) {
	t.Helper()

	if _, err := server(t).ExecContext(t.Context(), "CREATE DATABASE orbel_test"); err != nil {
		t.Logf("orbel_test is there: %v", err)
	}

	t.Chdir(t.TempDir())

	if err := errors.Join(
		os.WriteFile("go.mod", nil, 0o600),
		os.MkdirAll("database/migrations", 0o750),
		os.WriteFile(filepath.Join("database", "migrations", "0001_tables.sql"), []byte(migration), 0o600),
	); err != nil {
		t.Fatal(err)
	}
}

// withSessions is an API whose sessions are in its database.
func withSessions(app *orbel.App) {
	app.SessionStore(orbel.NewDatabaseSessions(app))
}

func TestTheSessionsOfAnAccountAreInTheDatabaseOfTheTests(t *testing.T) {
	inProject(t, createSessions)

	sessions := orbeltest.New(t, withSessions).App().Sessions()

	first, firstErr := sessions.Start(t.Context(), "7", "Zoé")
	old, oldErr := sessions.Start(t.Context(), "7", "Zoé")
	rotated, rotateErr := sessions.Rotate(t.Context(), old)

	if err := errors.Join(firstErr, oldErr, rotateErr); err != nil {
		t.Fatal(err)
	}

	got := []bool{opens(t, sessions, first), opens(t, sessions, old), opens(t, sessions, rotated)}
	// Twice: the second mark replaces the first one.
	endErr := errors.Join(sessions.EndAll(t.Context(), "7"), sessions.EndAll(t.Context(), "7"))
	got = append(got, opens(t, sessions, first), opens(t, sessions, rotated))

	if want := []bool{true, false, true, false, false}; endErr != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("EndAll = %v; first, old, rotated, then first, rotated = %v, want %v", endErr, got, want)
	}
}

func TestATestFindsNoRowOfAnotherOne(t *testing.T) {
	inProject(t, createSessions)

	session, err := orbeltest.New(t, withSessions).App().Sessions().Start(t.Context(), "7", "Ada")
	if err != nil {
		t.Fatal(err)
	}

	app := orbeltest.New(t, withSessions).App()
	if opens(t, app.Sessions(), session) || orbel.NewDatabaseSessions(app).DeleteExpired(t.Context()) != nil {
		t.Error("the session of another API of the tests is still there")
	}
}

// opens tells whether the session is found by its token.
func opens(t *testing.T, sessions *orbel.Sessions, session *orbel.Session) bool {
	t.Helper()

	_, err := sessions.Find(t.Context(), session.Token())
	if err != nil && !errors.Is(err, orbel.ErrNoSession) {
		t.Fatal(err)
	}

	return err == nil
}
