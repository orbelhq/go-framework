package orbel_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework/v3"
)

// createSessions is the migration that DatabaseSessions documents.
const createSessions = "CREATE TABLE sessions (id VARCHAR(64) PRIMARY KEY, content TEXT NOT NULL, " +
	"expires_at BIGINT NOT NULL)"

// inDatabase is an API whose sessions are in its database, and their store.
func inDatabase(t *testing.T) (*orbel.App, *orbel.DatabaseSessions) {
	t.Helper()

	var store *orbel.DatabaseSessions

	app := built(t, func(app *orbel.App) {
		store = orbel.NewDatabaseSessions(app)
		app.SessionStore(store)
	})

	if _, err := app.DB().ExecContext(t.Context(), createSessions); err != nil {
		t.Fatal(err)
	}

	return app, store
}

func TestTheSessionsOfTheDatabaseStartRotateAndEnd(t *testing.T) {
	app, _ := inDatabase(t)
	sessions := app.Sessions()
	first, old := startedSession(t, sessions), startedSession(t, sessions)

	rotated, err := sessions.Rotate(t.Context(), old)
	if err != nil {
		t.Fatal(err)
	}

	if got := opens(t, sessions, first, old, rotated); !reflect.DeepEqual(got, []bool{true, false, true}) {
		t.Errorf("first, old, rotated = %v, want true, false, true", got)
	}

	// Twice: the second mark replaces the first one.
	endErr := errors.Join(sessions.EndAll(t.Context(), "7"), sessions.EndAll(t.Context(), "7"))
	if got := opens(t, sessions, first, rotated); endErr != nil || !reflect.DeepEqual(got, []bool{false, false}) {
		t.Errorf("EndAll = %v, first, rotated = %v, want none", endErr, got)
	}
}

func TestAnExpiredValueIsNoValueAndLeavesAlone(t *testing.T) {
	_, store := inDatabase(t)
	ctx := t.Context()
	setErr := errors.Join(store.Set(ctx, "old", 1, -time.Second), store.Set(ctx, "new", 2, time.Minute))
	isOld, oldErr := store.Get(ctx, "old", new(int))
	isNew, newErr := store.Get(ctx, "new", new(int))

	if err := errors.Join(setErr, oldErr, newErr, store.DeleteExpired(ctx)); err != nil {
		t.Fatal(err)
	}

	got := []bool{isOld, isNew, wasThere(t, store, "old"), wasThere(t, store, "new"), wasThere(t, store, "new")}

	if !reflect.DeepEqual(got, []bool{false, true, false, true, false}) {
		t.Errorf("old, new, deleted old, new, new again = %v, want false, true, false, true, false", got)
	}
}

// wasThere deletes a key and tells whether it was there.
func wasThere(t *testing.T, store *orbel.DatabaseSessions, key string) bool {
	t.Helper()

	deleted, err := store.Delete(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}

	return deleted
}

func TestADatabaseWithoutTheTableOfTheSessionsIsAnError(t *testing.T) {
	store := orbel.NewDatabaseSessions(built(t, empty))
	_, getErr := store.Get(t.Context(), "key", new(int))
	_, deleteErr := store.Delete(t.Context(), "key")

	for _, err := range []error{getErr, deleteErr, store.Set(t.Context(), "key", make(chan int), 0)} {
		if err == nil {
			t.Error("a call that cannot work gave no error")
		}
	}
}

// manyExpired are the rows of two whole batches of 10,000, and of a part of one.
const manyExpired = "INSERT INTO sessions (id, content, expires_at) WITH RECURSIVE n (i) AS " +
	"(SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 20005) SELECT i, '1', 1 FROM n"

func TestEveryExpiredValueIsDeletedBatchAfterBatch(t *testing.T) {
	app, store := inDatabase(t)
	_, insertErr := app.DB().ExecContext(t.Context(), manyExpired)
	err := errors.Join(insertErr, store.Set(t.Context(), "new", 2, time.Minute), store.DeleteExpired(t.Context()))

	var left int

	countErr := app.DB().QueryRowContext(t.Context(), "SELECT COUNT(*) FROM sessions").Scan(&left)
	if left != 1 {
		t.Errorf("DeleteExpired = %v, %v, and leaves %d rows, want the only one that lasts", err, countErr, left)
	}
}

func TestADeletionThatFailsSaysIt(t *testing.T) {
	app, store := inDatabase(t)

	if _, err := app.DB().ExecContext(t.Context(), "DROP TABLE sessions"); err != nil {
		t.Fatal(err)
	}

	withoutTable := store.DeleteExpired(t.Context())

	if err := errors.Join(app.Close(), store.DeleteExpired(t.Context())); withoutTable == nil || err == nil {
		t.Errorf("DeleteExpired = %v without its table, then %v without its database, want errors", withoutTable, err)
	}
}
