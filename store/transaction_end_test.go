package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/store"
)

func TestAContextThatOutlivesItsTransactionChangesNothing(t *testing.T) {
	for _, s := range shops(t) {
		t.Run(s.kind, s.aContextThatOutlivesItsTransactionChangesNothing)
	}
}

func (s shop) aContextThatOutlivesItsTransactionChangesNothing(t *testing.T) {
	kept := contextOf(t, s.storage, succeeding)
	joined := s.storage.Transaction(kept, failing)

	if got := fmt.Sprint(errors.Is(s.take(kept), sql.ErrTxDone), " ", errors.Is(joined, sql.ErrTxDone), " ",
		s.state(t)); got != "true true stock 100, 0 orders, <nil>" {
		t.Errorf("an order with the context of an ended transaction = %v, then %s, want %v", joined, got,
			sql.ErrTxDone)
	}
}

func TestTheContextOfAFailedTransactionChangesNothing(t *testing.T) {
	for _, s := range shops(t) {
		t.Run(s.kind, s.theContextOfAFailedTransactionChangesNothing)
	}
}

func (s shop) theContextOfAFailedTransactionChangesNothing(t *testing.T) {
	failed := contextOf(t, s.storage, failing)
	panicked := contextOf(t, s.storage, func(context.Context) error { panic(errOutOfStock) })

	errs := []error{s.take(failed), s.take(panicked), s.order(failed), s.order(panicked)}
	if got := s.state(t); !slices.EqualFunc(errs, slices.Repeat([]error{sql.ErrTxDone}, 4), errors.Is) ||
		got != "stock 100, 0 orders, <nil>" {
		t.Errorf("an order with the context of a failed, then a panicked transaction, in it, then in one that joins it"+
			" = %v, then %s, want %v", errs, got, sql.ErrTxDone)
	}
}

func TestAContextThatOutlivesItsTransactionReadsNoUniqueColumn(t *testing.T) {
	s := stocked(t, store.NewStorage(t.TempDir()))

	kept := contextOf(t, s.storage, succeeding)
	errs := atOnce(
		func() error { return errOf(s.storage.Unique(kept, "orders", "product_id", 1, 0)) },
		func() error { return errOf(s.orders.Create(kept, newOrder{ProductID: 1})) },
		func() error { return errOf(s.storage.Unique(t.Context(), "products", "stock", 1, 0)) },
	)

	if !slices.EqualFunc(errs, []error{sql.ErrTxDone, sql.ErrTxDone, nil}, errors.Is) {
		t.Errorf("Unique and Create with the context of an ended transaction, then Unique with another = %v, want %v,"+
			" %v, nil", errs, sql.ErrTxDone, sql.ErrTxDone)
	}
}

// contextOf is the context of a transaction of the storage whose work ends with end, which may panic.
func contextOf(t *testing.T, storage *store.Storage, end func(ctx context.Context) error) context.Context {
	t.Helper()

	var kept context.Context

	_ = panicOf(func() {
		_ = storage.Transaction(t.Context(), func(ctx context.Context) error {
			kept = ctx

			return end(ctx)
		})
	})

	return kept
}

// succeeding is work that changes nothing.
func succeeding(context.Context) error {
	return nil
}

func TestAGoroutineThatOutlivesItsWorkWritesInTheTransactionOrNotAtAll(t *testing.T) {
	for _, s := range shops(t) {
		t.Run(s.kind, s.aGoroutineThatOutlivesItsWorkWritesInTheTransactionOrNotAtAll)
	}
}

func (s shop) aGoroutineThatOutlivesItsWorkWritesInTheTransactionOrNotAtAll(t *testing.T) {
	var written atomic.Int64

	started, late := make(chan struct{}), make(chan error)
	err := s.storage.Transaction(t.Context(), func(ctx context.Context) error {
		go func() { late <- s.orderUntilEnd(ctx, &written, started) }()
		<-started

		return nil
	})
	refused := <-late

	// On SQL, the last order may be inserted, then refused as it reads itself back after the commit.
	got, inserted := fmt.Sprint(err, " ", errors.Is(refused, sql.ErrTxDone), " ", s.state(t)),
		map[string]int64{"sqlite": 1}[s.kind]
	if n := written.Load(); !slices.Contains([]string{orders(n), orders(n + inserted)}, got) {
		t.Errorf("Transaction, the late order, then the storage = %s, want %d orders written, then %v", got, n,
			sql.ErrTxDone)
	}
}

// orders is the outcome of a transaction that wrote n orders, then refused one.
func orders(n int64) string {
	return fmt.Sprintf("<nil> true stock 100, %d orders, <nil>", n)
}

// orderUntilEnd records orders with the context of a transaction until it ends, and counts those recorded; started
// closes once the first is.
func (s shop) orderUntilEnd(ctx context.Context, written *atomic.Int64, started chan<- struct{}) error {
	err := errOf(s.orders.Create(ctx, newOrder{ProductID: 1}))
	close(started)

	for ; err == nil; err = errOf(s.orders.Create(ctx, newOrder{ProductID: 1})) {
		written.Add(1)
	}

	return err
}

func TestSQLTxRunsInTheTransaction(t *testing.T) {
	s := stocked(t, store.NewSQLStorage(shopDatabase(t), database.SQLite))
	err := s.storage.Transaction(t.Context(), func(ctx context.Context) error {
		tx, _ := s.storage.SQLTx(ctx)
		_, err := tx.ExecContext(ctx, "INSERT INTO orders (product_id) VALUES (1)")
		seen, seenErr := s.orders.Paginate(ctx, first, nil)

		return errors.Join(err, seenErr, fmt.Errorf("%d orders seen: %w", seen.Total, errOutOfStock))
	})

	if got := fmt.Sprint(err, ", then ", s.state(t)); got != "1 orders seen: out of stock, then stock 100, 0 orders,"+
		" <nil>" {
		t.Errorf("an order inserted through SQLTx, then the work failed = %s, want it seen, then rolled back", got)
	}
}
