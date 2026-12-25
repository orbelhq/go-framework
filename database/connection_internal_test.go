package database

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"slices"
	"testing"
)

func TestAConnectionThatBreaksBeforeTheAnswerIsLost(t *testing.T) {
	for _, failure := range []error{io.EOF, io.ErrUnexpectedEOF, &net.OpError{Op: "read", Err: errDown}} {
		db := pooled(t, mainServer(), &server{failures: []error{failure}})
		_, err := db.ExecContext(t.Context(), "WRITE")

		got := []bool{db.IsLost(err), db.IsBusy(err), errors.Is(err, failure)}

		if !slices.Equal(got, []bool{true, false, true}) {
			t.Errorf("a write that ends with %v is lost, busy, itself = %v, want it only lost", failure, got)
		}
	}
}

func TestOnlyTheErrorsOfTheDatabaseAreLost(t *testing.T) {
	db := &DB{Dialect: Postgres}

	if !db.IsLost(driver.ErrBadConn) || db.IsLost(errDown) || db.IsLost(io.EOF) {
		t.Error("a bad connection is lost, and the error of another service is not")
	}
}

func TestEveryStepOnAConnectionMarksItsError(t *testing.T) {
	steps := map[string]func(ctx context.Context, db *DB) error{
		"ping":     func(ctx context.Context, db *DB) error { return db.PingContext(ctx) },
		"begin":    func(ctx context.Context, db *DB) error { _, err := db.BeginTx(ctx, nil); return err },
		"prepare":  func(ctx context.Context, db *DB) error { _, err := db.PrepareContext(ctx, "READ"); return err },
		"query":    func(ctx context.Context, db *DB) error { return db.QueryRowContext(ctx, "READ").Err() },
		"commit":   committed,
		"prepared": func(ctx context.Context, db *DB) error { return db.QueryRowContext(ctx, "READ", 1).Err() },
	}
	before := map[string]int{"commit": 1, "prepared": 1}

	for name, step := range steps {
		db := pooled(t, mainServer(), &server{failures: append(make([]error, before[name]), io.EOF)})

		if err := step(t.Context(), db); !db.IsLost(err) {
			t.Errorf("%s = %v, want a lost connection", name, err)
		}
	}
}

// committed commits an empty transaction.
func committed(ctx context.Context, db *DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	return tx.Commit()
}

func TestTheEndOfACallIsNotAnOutage(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	marked := &connection{servers: &servers{}}

	stop()

	if err := marked.mark(ctx, io.EOF); !errors.Is(err, io.EOF) || (&DB{Dialect: Postgres}).IsLost(err) {
		t.Errorf("the error of a call that ended = %v, want it as it is", err)
	}
}

func TestAStatementWhosePlanIsOldRunsAgain(t *testing.T) {
	changed := &server{failures: []error{changedPlan}}
	db := pooled(t, mainServer(), changed)

	if err := db.QueryRowContext(t.Context(), "READ").Err(); err != nil || ranBy(changed) != "READ READ" {
		t.Errorf("a read after a change of its table = %v, ran %s, want it run twice", err, ranBy(changed))
	}
}

func TestATransactionWhosePlanIsOldIsBusy(t *testing.T) {
	changed := &server{failures: []error{nil, changedPlan}}
	db := pooled(t, mainServer(), changed)

	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	readErr := tx.QueryRowContext(t.Context(), "READ").Err()

	if err := tx.Rollback(); err != nil || !db.IsBusy(readErr) || ranBy(changed) != "BEGIN READ ROLLBACK" {
		t.Errorf("a read in a transaction = %v, ran %s, want a busy database, asked once", readErr, ranBy(changed))
	}
}

func TestAStatementWithoutAContextStaysAsItIs(t *testing.T) {
	db := pooled(t, mainServer(), &server{plain: true})

	if _, err := db.ExecContext(t.Context(), "WRITE", 1); err != nil {
		t.Errorf("a statement of an old driver = %v, want no error", err)
	}
}

func TestAPreparedStatementWithAnOldPlanIsPreparedAgain(t *testing.T) {
	first, second := &server{failures: []error{nil, changedPlan}}, &server{}
	db := pooled(t, mainServer(), first, second)

	if _, err := db.ExecContext(t.Context(), "WRITE", 1); err != nil || ranBy(second) != "PREPARE WRITE" {
		t.Errorf("a statement with an old plan = %v, want it prepared on another connection", err)
	}
}
