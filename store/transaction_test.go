package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/store"
)

// Product is a model with a stock, and Order one that takes two of it.
type (
	Product struct {
		ID    int `json:"id"`
		Stock int `json:"stock"`
	}
	Order struct {
		ID        int `json:"id"`
		ProductID int `json:"product_id"`
	}
	stockChange struct {
		Stock int `json:"stock"`
	}
	newOrder struct {
		ProductID int `json:"product_id"`
	}
)

var errOutOfStock = errors.New("out of stock")

// shop is a storage with a product of 100 units and its orders.
type shop struct {
	kind     string
	storage  *store.Storage
	products *store.Table[Product]
	orders   *store.Table[Order]
}

// shops are a JSON shop and a SQLite one, opened as an API opens its database.
func shops(t *testing.T) []shop {
	t.Helper()

	onJSON := stocked(t, store.NewStorage(t.TempDir()))
	onSQLite := stocked(t, store.NewSQLStorage(shopDatabase(t), database.SQLite))
	onJSON.kind, onSQLite.kind = "json", "sqlite"

	return []shop{onJSON, onSQLite}
}

// shopDatabase is a SQLite database with the tables of a shop, opened as an API opens its database.
func shopDatabase(t *testing.T) *sql.DB {
	t.Helper()

	db, _, err := database.Open(t.Context(), "sqlite:"+filepath.Join(t.TempDir(), "shop.sqlite"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })
	execute(t, db, "CREATE TABLE products (id INTEGER PRIMARY KEY AUTOINCREMENT, stock INTEGER NOT NULL);"+
		"CREATE TABLE orders (id INTEGER PRIMARY KEY AUTOINCREMENT, product_id INTEGER NOT NULL)")

	return db
}

// stocked is the shop of the storage, with its product.
func stocked(t *testing.T, storage *store.Storage) shop {
	t.Helper()

	s := shop{storage: storage, products: store.NewTable[Product](storage)}
	s.orders = store.NewTable[Order](storage)
	createOne(t, s.products, stockChange{Stock: 100})

	return s
}

// order takes two units of the product and records the order, in one transaction.
func (s shop) order(ctx context.Context) error {
	return s.storage.Transaction(ctx, s.take)
}

// take locks the product and reserves two units of it.
func (s shop) take(ctx context.Context) error {
	product, err := s.products.Lock(ctx, 1)
	if err != nil {
		return err
	}

	return s.reserve(ctx, product)
}

// reserve lowers the stock by two and records the order, or refuses it when the stock is short.
func (s shop) reserve(ctx context.Context, product Product) error {
	if product.Stock < 2 {
		return errOutOfStock
	}

	if _, err := s.products.Update(ctx, product.ID, stockChange{Stock: product.Stock - 2}); err != nil {
		return err
	}

	_, err := s.orders.Create(ctx, newOrder{ProductID: product.ID})

	return err
}

// state is the stock of the product and the number of orders.
func (s shop) state(t *testing.T) string {
	t.Helper()

	product, err := s.products.Find(context.WithoutCancel(t.Context()), 1)
	orders, ordersErr := s.orders.Paginate(context.WithoutCancel(t.Context()), first, nil)

	return fmt.Sprintf("stock %d, %d orders, %v", product.Stock, orders.Total, errors.Join(err, ordersErr))
}

func TestATransactionWithALockSellsTheStockOnce(t *testing.T) {
	for _, s := range shops(t) {
		t.Run(s.kind, s.aTransactionWithALockSellsTheStockOnce)
	}
}

func (s shop) aTransactionWithALockSellsTheStockOnce(t *testing.T) {
	errs := make([]error, 60)

	var group sync.WaitGroup
	for i := range errs {
		group.Go(func() { errs[i] = s.order(t.Context()) })
	}

	group.Wait()

	refused := len(slices.DeleteFunc(errs, func(err error) bool { return !errors.Is(err, errOutOfStock) }))
	if got := fmt.Sprint(s.state(t), ", ", refused, " refused"); got != "stock 0, 50 orders, <nil>, 10 refused" {
		t.Errorf("60 orders of 2 at once from 100 = %s, %v, want 50 orders and 10 refused", got, errs)
	}
}

func TestAnErrorOfTheWorkLeavesTheStorageAsItWas(t *testing.T) {
	for _, s := range shops(t) {
		t.Run(s.kind, s.anErrorOfTheWorkLeavesTheStorageAsItWas)
	}
}

func (s shop) anErrorOfTheWorkLeavesTheStorageAsItWas(t *testing.T) {
	err := s.storage.Transaction(t.Context(), func(ctx context.Context) error {
		return errors.Join(s.take(ctx), errOutOfStock)
	})

	if got := s.state(t); !errors.Is(err, errOutOfStock) || got != "stock 100, 0 orders, <nil>" {
		t.Errorf("Transaction = %v, then %s, want the error and nothing changed", err, got)
	}
}

func TestAPanicRollsBackAndGoesOn(t *testing.T) {
	for _, s := range shops(t) {
		t.Run(s.kind, s.aPanicRollsBackAndGoesOn)
	}
}

func (s shop) aPanicRollsBackAndGoesOn(t *testing.T) {
	recovered := panicOf(func() {
		_ = s.storage.Transaction(t.Context(), func(ctx context.Context) error {
			panic(errors.Join(s.take(ctx), errOutOfStock))
		})
	})

	if got := s.state(t); !errors.Is(recovered, errOutOfStock) || got != "stock 100, 0 orders, <nil>" {
		t.Errorf("recovered %v, then %s, want the panic and nothing changed", recovered, got)
	}
}

// panicOf is the error with which the function panics.
func panicOf(run func()) (recovered error) {
	defer func() { recovered, _ = recover().(error) }()

	run()

	return nil
}

func TestATransactionInsideAnotherIsPartOfIt(t *testing.T) {
	for _, s := range shops(t) {
		t.Run(s.kind, s.aTransactionInsideAnotherIsPartOfIt)
	}
}

func (s shop) aTransactionInsideAnotherIsPartOfIt(t *testing.T) {
	err := s.storage.Transaction(t.Context(), func(ctx context.Context) error {
		return errors.Join(s.order(ctx), s.storage.Transaction(ctx, failing))
	})

	if got := s.state(t); !errors.Is(err, errOutOfStock) || got != "stock 100, 0 orders, <nil>" {
		t.Errorf("Transaction = %v, then %s, want the inner error to roll back the outer order", err, got)
	}
}

// failing is work that fails.
func failing(context.Context) error {
	return errOutOfStock
}

func TestALockNeedsATransactionAndAModel(t *testing.T) {
	for _, s := range shops(t) {
		t.Run(s.kind, s.aLockNeedsATransactionAndAModel)
	}
}

func (s shop) aLockNeedsATransactionAndAModel(t *testing.T) {
	_, outside := s.products.Lock(t.Context(), 1)

	var missing error
	err := s.storage.Transaction(t.Context(), func(ctx context.Context) error {
		_, missing = s.products.Lock(ctx, 2)

		return nil
	})

	if got := fmt.Sprint(outside, "; ", missing, "; ", err); got != fmt.Sprint(store.ErrNoTransaction)+
		"; Product 2 does not exist; <nil>" {
		t.Errorf("Lock outside, then of a missing model = %s", got)
	}
}

func TestATransactionOfAnEndedContextReturnsItsError(t *testing.T) {
	for _, s := range shops(t) {
		t.Run(s.kind, s.aTransactionOfAnEndedContextReturnsItsError)
	}
}

func (s shop) aTransactionOfAnEndedContextReturnsItsError(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := s.order(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Transaction = %v, want %v", err, context.Canceled)
	}
}

func TestSQLTxGivesTheTransactionOfASQLStorage(t *testing.T) {
	for _, s := range shops(t) {
		t.Run(s.kind, s.sQLTxGivesTheTransactionOfASQLStorage)
	}
}

func (s shop) sQLTxGivesTheTransactionOfASQLStorage(t *testing.T) {
	_, outside := s.storage.SQLTx(t.Context())

	var inside bool
	err := s.storage.Transaction(t.Context(), func(ctx context.Context) error {
		_, inside = s.storage.SQLTx(ctx)

		return nil
	})

	if got := fmt.Sprint(outside, inside, err); got != fmt.Sprint(false, s.kind == "sqlite", nil) {
		t.Errorf("SQLTx outside, inside, error = %s", got)
	}
}

func TestASeedGoesInWholeOrNotAtAll(t *testing.T) {
	for _, s := range shops(t) {
		t.Run(s.kind, s.aSeedGoesInWholeOrNotAtAll)
	}
}

func (s shop) aSeedGoesInWholeOrNotAtAll(t *testing.T) {
	seeder := store.NewSeeder(s.storage)

	err := seeder.Table(t.Context(), "orders", 10, fifthFails)
	if got := fmt.Sprint(s.state(t), seeder.Counts()); err == nil || got != "stock 100, 0 orders, <nil>map[]" {
		t.Errorf("Seeder.Table = %v, then %s, want no order", err, got)
	}
}

// fifthFails is an order, but the fifth cannot be inserted: too large for a JSON file, with a column that the orders
// table lacks.
func fifthFails(_ *store.Fake, n int) any {
	if n == 5 {
		return newNote{ProductID: 1, Note: strings.Repeat("a", 9<<20)}
	}

	return newOrder{ProductID: 1}
}
