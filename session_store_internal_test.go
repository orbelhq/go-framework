package orbel

import (
	"testing"

	"github.com/orbelhq/go-framework/v3/database"
)

// upserts are the statements that write a session, by the database.
var upserts = map[database.Dialect]string{
	database.Postgres: "INSERT INTO sessions (id, content, expires_at) VALUES ($1, $2, $3) " +
		"ON CONFLICT (id) DO UPDATE SET content = $4, expires_at = $5",
	database.MySQL: "INSERT INTO sessions (id, content, expires_at) VALUES (?, ?, ?) " +
		"ON DUPLICATE KEY UPDATE content = ?, expires_at = ?",
}

func TestEachDatabaseReplacesASessionInItsOwnWords(t *testing.T) {
	for dialect, want := range upserts {
		if got := (&DatabaseSessions{dialect: dialect}).upsert(); got != want {
			t.Errorf("%s: %s, want %s", dialect.Name(), got, want)
		}
	}
}

func TestTheDeletionOfABatchIsTheOneOfTheDialect(t *testing.T) {
	for dialect, want := range map[database.Dialect]string{
		database.MySQL: "DELETE FROM sessions WHERE expires_at <= ? LIMIT 10000",
		database.Postgres: "DELETE FROM sessions WHERE id IN " +
			"(SELECT id FROM sessions WHERE expires_at <= $1 LIMIT 10000)",
	} {
		if got := expiredDeletion(dialect, "sessions"); got != want {
			t.Errorf("expiredDeletion(%s) = %s, want %s", dialect.Name(), got, want)
		}
	}
}
