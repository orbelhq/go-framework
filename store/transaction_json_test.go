package store_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/store"
)

// newNote is an order with a note, as large as needed.
type newNote struct {
	ProductID int    `json:"product_id"`
	Note      string `json:"note"`
}

func TestAJSONTransactionWritesNoFileWhenOneIsFull(t *testing.T) {
	s := stocked(t, store.NewStorage(t.TempDir()))
	err := s.storage.Transaction(t.Context(), func(ctx context.Context) error {
		_, err := store.NewTable[Receipt](s.storage).Create(ctx, newNote{ProductID: 1, Note: strings.Repeat("a", 9<<20)})

		return errors.Join(s.take(ctx), err)
	})

	if got := s.state(t); !errors.Is(err, store.ErrFull) || got != "stock 100, 0 orders, <nil>" {
		t.Errorf("Transaction = %v, then %s, want ErrFull and neither the orders nor the products, before the"+
			" receipts by name, written", err, got)
	}
}

// Receipt is a note on a sale, stored after the orders and the products by name.
type Receipt struct {
	ID   int    `json:"id"`
	Note string `json:"note"`
}

func TestAJSONTransactionKeepsTheLimitOfAWriteThatADeleteFollows(t *testing.T) {
	s := stocked(t, store.NewStorage(t.TempDir()))
	err := s.storage.Transaction(t.Context(), func(ctx context.Context) error {
		order, err := s.orders.Create(ctx, newOrder{ProductID: 1})
		_, tooLarge := s.orders.Create(ctx, newNote{ProductID: 1, Note: strings.Repeat("a", 9<<20)})

		return errors.Join(err, tooLarge, s.orders.Delete(ctx, order.ID))
	})

	if got := s.state(t); !errors.Is(err, store.ErrFull) || got != "stock 100, 0 orders, <nil>" {
		t.Errorf("an order past the limit, then a delete in the same transaction = %v, then %s, want ErrFull", err,
			got)
	}
}

func TestAJSONTransactionReadsWithTheContextOfEachCall(t *testing.T) {
	s := stocked(t, store.NewStorage(t.TempDir()))
	err := s.storage.Transaction(t.Context(), func(ctx context.Context) error {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()

		return errors.Join(s.take(ctx), errOf(s.products.Find(cancelled, 1)))
	})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("a read with a cancelled context in a transaction = %v, want %v", err, context.Canceled)
	}
}

func TestAJSONTransactionStopsAtTheFirstFileItCannotWrite(t *testing.T) {
	dir := t.TempDir()
	s := stocked(t, store.NewStorage(dir))
	err := s.storage.Transaction(t.Context(), func(ctx context.Context) error {
		return errors.Join(s.take(ctx), os.MkdirAll(filepath.Join(dir, "orders.json", "taken"), 0o750))
	})
	product, findErr := s.products.Find(t.Context(), 1)

	if got := fmt.Sprint(product.Stock, " ", findErr); err == nil || got != "100 <nil>" {
		t.Errorf("Transaction = %v, then stock %s, want an error and the products, after the orders by name, not"+
			" written", err, got)
	}
}

func TestALockReadsTheRowForUpdateOnPostgreSQLAndMySQL(t *testing.T) {
	for _, dialect := range []database.Dialect{database.Postgres, database.MySQL} {
		t.Run(dialect.Name(), lockedOn(dialect))
	}
}

// lockedOn fails the test unless Lock reads the row FOR UPDATE with the dialect, which a SQLite database stands in
// for, the clause taken out.
func lockedOn(dialect database.Dialect) func(*testing.T) {
	return func(t *testing.T) {
		sent := []string{}
		db := sql.OpenDB(forUpdate{base: openSQLite(t, "base.db").Driver(), name: filepath.Join(t.TempDir(), "app.db"),
			sent: &sent})
		t.Cleanup(func() { _ = db.Close() })
		execute(t, db, "CREATE TABLE products (id INTEGER PRIMARY KEY, stock INTEGER)")

		storage := store.NewSQLStorage(db, dialect)
		err := storage.Transaction(t.Context(), func(ctx context.Context) error {
			return errOf(store.NewTable[Product](storage).Lock(ctx, 1))
		})

		if locks := slices.ContainsFunc(sent, isForUpdate); !locks || err == nil {
			t.Errorf("Lock = %v, sent %q, want a SELECT FOR UPDATE of no row", err, sent)
		}
	}
}

// isForUpdate tells whether the statement locks the rows it reads.
func isForUpdate(statement string) bool {
	return strings.HasPrefix(statement, "SELECT * FROM") && strings.HasSuffix(statement, " FOR UPDATE")
}

// forUpdate is a SQLite database that records each statement, then runs it without FOR UPDATE.
type forUpdate struct {
	base driver.Driver
	name string
	sent *[]string
}

func (d forUpdate) Connect(context.Context) (driver.Conn, error) {
	conn, err := d.base.Open(d.name)

	return forUpdateConn{Conn: conn, sent: d.sent}, err
}

func (d forUpdate) Driver() driver.Driver { return d.base }

// forUpdateConn prepares each statement, so that it records them all.
type forUpdateConn struct {
	driver.Conn
	sent *[]string
}

func (c forUpdateConn) Prepare(query string) (driver.Stmt, error) {
	*c.sent = append(*c.sent, query)

	return c.Conn.Prepare(strings.TrimSuffix(query, " FOR UPDATE"))
}

func TestTheGoroutinesOfAWorkShareItsTransaction(t *testing.T) {
	for _, s := range shops(t) {
		t.Run(s.kind, s.theGoroutinesOfAWorkShareItsTransaction)
	}
}

func (s shop) theGoroutinesOfAWorkShareItsTransaction(t *testing.T) {
	err := s.storage.Transaction(t.Context(), s.orderAtOnce)

	if got := s.state(t); err != nil || got != "stock 100, 8 orders, <nil>" {
		t.Errorf("8 orders at once in one transaction = %v, then %s", err, got)
	}
}

// orderAtOnce records 8 orders at once, with the ctx of the transaction, while 8 other goroutines read them.
func (s shop) orderAtOnce(ctx context.Context) error {
	order := func() error { return errOf(s.orders.Create(ctx, newOrder{ProductID: 1})) }
	read := func() error { return errOf(s.orders.Paginate(ctx, first, nil)) }

	return errors.Join(atOnce(slices.Repeat([]func() error{order, read}, 8)...)...)
}

func TestAWorkWhoseContextEndsIsRolledBack(t *testing.T) {
	for _, s := range shops(t) {
		t.Run(s.kind, s.aWorkWhoseContextEndsIsRolledBack)
	}
}

func (s shop) aWorkWhoseContextEndsIsRolledBack(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	err := s.storage.Transaction(ctx, func(ctx context.Context) error {
		defer cancel()

		return s.take(ctx)
	})

	if got := s.state(t); !errors.Is(err, context.Canceled) || got != "stock 100, 0 orders, <nil>" {
		t.Errorf("Transaction = %v, then %s, want %v and nothing changed", err, got, context.Canceled)
	}
}

func TestASeedRowMayReadTheStorage(t *testing.T) {
	s := stocked(t, store.NewStorage(t.TempDir()))
	err := store.NewSeeder(s.storage).Table(t.Context(), "orders", 2, func(*store.Fake, int) any {
		product, _ := s.products.Find(t.Context(), 1)

		return newOrder{ProductID: product.ID}
	})

	if got := s.state(t); err != nil || got != "stock 100, 2 orders, <nil>" {
		t.Errorf("Seeder.Table = %v, then %s, want 2 orders of the product", err, got)
	}
}

func TestASeedOfNoRowInsertsNothing(t *testing.T) {
	seeder := store.NewSeeder(store.NewStorage(t.TempDir()))

	if err := seeder.Table(t.Context(), "orders", -1, fifthFails); err != nil || len(seeder.Counts()) != 0 {
		t.Errorf("Seeder.Table of -1 rows = %v, %v, want nothing inserted", err, seeder.Counts())
	}
}

// atOnce runs the calls at once and returns their errors, in their order.
func atOnce(calls ...func() error) []error {
	errs := make([]error, len(calls))

	var group sync.WaitGroup
	for i, call := range calls {
		group.Go(func() { errs[i] = call() })
	}

	group.Wait()

	return errs
}
