package database

import (
	"testing"
	"testing/synctest"
	"time"
)

// counted is a write that counts its runs.
func counted(runs *int) func() error {
	return func() error {
		*runs++

		return nil
	}
}

func TestAWriteThatWaitsTooLongIsBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db, start, runs := &DB{Dialect: SQLite, turns: turnsOf(SQLite)}, time.Now(), 0
		refused := db.InTurn(t.Context(), func() error { return db.InTurn(t.Context(), counted(&runs)) })

		if !db.IsBusy(refused) || time.Since(start) != lockWait {
			t.Errorf("a write that waits = %v after %s, want it busy after %s", refused, time.Since(start), lockWait)
		}

		if err := db.InTurn(t.Context(), counted(&runs)); err != nil || runs != 1 {
			t.Errorf("the next write = %v, %d runs, want it alone to run", err, runs)
		}
	})
}

func TestTheWritesOfAServerDoNotWaitForEachOther(t *testing.T) {
	db, runs := &DB{Dialect: Postgres, turns: turnsOf(Postgres)}, 0

	err := db.InTurn(t.Context(), func() error { return db.InTurn(t.Context(), counted(&runs)) })
	if err != nil || runs != 1 {
		t.Errorf("a write inside another one = %v, %d runs", err, runs)
	}
}
