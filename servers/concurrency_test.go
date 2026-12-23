package servers_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/orbelhq/go-framework/v3/domain"
	"github.com/orbelhq/go-framework/v3/store"
)

var errSoldOut = errors.New("sold out")

func TestOfTwoChangesAtOnceTheSecondSeesTheFirst(t *testing.T) {
	products := productTable(t)
	createAll(t, products, newProduct{Name: "Jazz", Stock: 3})

	errs := atOnce(func() error {
		_, err := products.Change(context.WithoutCancel(t.Context()), 1, takeOne)

		return err
	})
	left, err := products.Find(t.Context(), 1)
	refused := slices.DeleteFunc(errs, func(err error) bool { return !errors.Is(err, errSoldOut) })

	if left.Stock != 0 || err != nil || len(refused) != cap(errs)-3 {
		t.Errorf("stock %d, %d refused, %v; want 0 and all but three refused", left.Stock, len(refused), err)
	}
}

// takeOne is a rule: a product without stock is not sold.
func takeOne(product *Product) error {
	if product.Stock == 0 {
		return errSoldOut
	}

	product.Stock--

	return nil
}

// atOnce runs the work eight times at once and gives the errors.
func atOnce(work func() error) []error {
	errs := make([]error, 8)

	var group sync.WaitGroup

	for i := range errs {
		group.Go(func() { errs[i] = work() })
	}

	group.Wait()

	return errs
}

func TestATransactionKeepsAllItsWritesOrNone(t *testing.T) {
	storage := serverStorage(t)
	products := store.NewTable[Product](storage)
	err := storage.Transaction(t.Context(), func(ctx context.Context) error {
		_, first := products.Create(ctx, newProduct{Name: "Jazz"})
		_, second := products.Create(ctx, newProduct{Name: "Jazz"})

		return errors.Join(first, second)
	})
	page, pageErr := products.Paginate(t.Context(), store.PageRequest{Number: 1, Size: 10}, nil)

	if err == nil || page.Total != 0 || pageErr != nil {
		t.Errorf("Transaction = %v, then %d products, %v; want the first undone with the second", err, page.Total, pageErr)
	}
}

func TestADeleteThatAForeignKeyRefusesIsRefused(t *testing.T) {
	storage := serverStorage(t)
	products := store.NewTable[Product](storage)
	createAll(t, products, newProduct{Name: "Jazz"})

	if _, err := store.NewTable[Review](storage).Create(t.Context(), Review{ProductID: 1}); err != nil {
		t.Fatal(err)
	}

	err := products.Delete(t.Context(), 1)
	if _, refused := errors.AsType[*domain.RefusedError](err); !refused {
		t.Errorf("Delete of a reviewed product = %v, want a refusal", err)
	}
}
