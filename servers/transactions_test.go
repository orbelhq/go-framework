package servers_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/orbelhq/go-framework/store"
)

// Stock is a number of units, and Sale one that takes two of them.
type (
	Stock struct {
		ID    int `json:"id"`
		Units int `json:"units"`
	}
	Sale struct {
		ID      int `json:"id"`
		StockID int `json:"stock_id"`
	}
	unitsChange struct {
		Units int `json:"units"`
	}
	newSale struct {
		StockID int `json:"stock_id"`
	}
)

// createStocks are the tables of the stocks and of their sales on each server.
var createStocks = map[string]string{
	"postgres": "CREATE TABLE stocks (id SERIAL PRIMARY KEY, units INTEGER NOT NULL); " +
		"CREATE TABLE sales (id SERIAL PRIMARY KEY, stock_id INTEGER NOT NULL)",
	"mysql": "CREATE TABLE stocks (id INT AUTO_INCREMENT PRIMARY KEY, units INT NOT NULL); " +
		"CREATE TABLE sales (id INT AUTO_INCREMENT PRIMARY KEY, stock_id INT NOT NULL)",
}

var errSoldOut = errors.New("sold out")

// counter sells the units of one stock.
type counter struct {
	storage *store.Storage
	stocks  *store.Table[Stock]
	sales   *store.Table[Sale]
}

func TestATransactionWithALockSellsTheStockOnceOnTheServer(t *testing.T) {
	c := newCounter(t)
	errs := c.sellAtOnce(t, 60)
	refused := len(slices.DeleteFunc(errs, func(err error) bool { return !errors.Is(err, errSoldOut) }))
	if got := fmt.Sprint(c.state(t), ", ", refused, " refused"); got != "0 units, 50 sales, <nil>, 10 refused" {
		t.Errorf("60 sales of 2 at once from 100 = %s, %v", got, errs)
	}
}

// sellAtOnce sells two units that many times at once, and gives the error of each sale.
func (c counter) sellAtOnce(t *testing.T, count int) []error {
	t.Helper()

	errs := make([]error, count)

	var group sync.WaitGroup
	for i := range errs {
		group.Go(func() { errs[i] = c.storage.Transaction(t.Context(), c.sell) })
	}

	group.Wait()

	return errs
}

// state is the units of the stock and the number of sales.
func (c counter) state(t *testing.T) string {
	t.Helper()

	stock, err := c.stocks.Find(t.Context(), 1)
	sales, salesErr := c.sales.Paginate(t.Context(), store.PageRequest{Number: 1, Size: 1}, nil)

	return fmt.Sprintf("%d units, %d sales, %v", stock.Units, sales.Total, errors.Join(err, salesErr))
}

// newCounter is a stock of 100 units on the server.
func newCounter(t *testing.T) counter {
	t.Helper()

	db, dialect := server(t)
	_, err := db.ExecContext(t.Context(), createStocks[dialect.Name()])
	storage := store.NewSQLStorage(db, dialect)
	c := counter{storage: storage, stocks: store.NewTable[Stock](storage), sales: store.NewTable[Sale](storage)}

	if _, createErr := c.stocks.Create(t.Context(), unitsChange{Units: 100}); errors.Join(err, createErr) != nil {
		t.Fatal(errors.Join(err, createErr))
	}

	return c
}

// sell locks the stock and takes two units of it.
func (c counter) sell(ctx context.Context) error {
	stock, err := c.stocks.Lock(ctx, 1)
	if err != nil {
		return err
	}

	return c.take(ctx, stock)
}

// take lowers the stock by two and records the sale, or refuses it when the stock is short.
func (c counter) take(ctx context.Context, stock Stock) error {
	if stock.Units < 2 {
		return errSoldOut
	}

	if _, err := c.stocks.Update(ctx, stock.ID, unitsChange{Units: stock.Units - 2}); err != nil {
		return err
	}

	_, err := c.sales.Create(ctx, newSale{StockID: stock.ID})

	return err
}

func TestAFailedCallEndsTheTransactionWithItsError(t *testing.T) {
	storage := serverStorage(t)
	products := store.NewTable[Product](storage)
	err := storage.Transaction(t.Context(), func(ctx context.Context) error {
		_, first := products.Create(ctx, newProduct{Name: "Desk"})
		_, again := products.Create(ctx, newProduct{Name: "Desk"})

		return errors.Join(first, again)
	})

	page, pageErr := products.Paginate(t.Context(), store.PageRequest{Number: 1, Size: 1}, nil)
	if got := fmt.Sprint(errors.Is(err, store.ErrConflict), page.Total, pageErr); got != "true 0 <nil>" {
		t.Errorf("Transaction = %v, then conflict, products, error = %s, want ErrConflict and no product", err, got)
	}
}

func TestTheGoroutinesOfAWorkShareItsTransactionOnTheServer(t *testing.T) {
	c := newCounter(t)
	err := c.storage.Transaction(t.Context(), c.sellAndCountAtOnce)

	if got := c.state(t); err != nil || got != "100 units, 8 sales, <nil>" {
		t.Errorf("8 sales and 8 counts at once in one transaction = %v, then %s", err, got)
	}
}

// sellAndCountAtOnce records 8 sales at once, with the ctx of the transaction, while 8 goroutines count them.
func (c counter) sellAndCountAtOnce(ctx context.Context) error {
	errs := make([]error, 16)

	var group sync.WaitGroup
	for i := range 8 {
		group.Go(func() { errs[i] = errOf(c.sales.Create(ctx, newSale{StockID: 1})) })
		group.Go(func() { errs[8+i] = errOf(c.sales.Paginate(ctx, store.PageRequest{Number: 1, Size: 5}, nil)) })
	}

	group.Wait()

	return errors.Join(errs...)
}

// errOf is the error of a call.
func errOf[T any](_ T, err error) error {
	return err
}
