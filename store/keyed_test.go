package store_test

import (
	"errors"
	"testing"

	"github.com/orbelhq/go-framework/v2/domain"
	"github.com/orbelhq/go-framework/v2/store"
)

// OrderID is a UUID that the domain gives.
type OrderID string

// Order is a model whose id is a text.
type Order struct {
	ID    OrderID `json:"id"`
	Label string  `json:"label" store:"unique"`
}

const createOrders = "CREATE TABLE orders (id TEXT PRIMARY KEY, label TEXT NOT NULL UNIQUE)"

// first and second are orders that a domain made.
var (
	first  = Order{ID: "0195f3a0-0000-7000-8000-000000000001", Label: "A-1"}
	second = Order{ID: "0195f3a0-0000-7000-8000-000000000002", Label: "A-2"}
)

func orders(t *testing.T) *store.KeyedTable[Order, OrderID] {
	t.Helper()

	table := store.NewKeyedTable[Order, OrderID](migrated(t, createOrders))
	if _, err := table.Create(t.Context(), first); err != nil {
		t.Fatal(err)
	}

	return table
}

func TestATableStoresTheIDThatTheDomainGives(t *testing.T) {
	table := orders(t)
	created, createErr := table.Create(t.Context(), second)
	found, findErr := table.FindMany(t.Context(), []OrderID{second.ID, "unknown"})

	expect(t, "{"+string(second.ID)+" A-2} <nil>", created, createErr)
	expect(t, "1 A-2 <nil>", len(found), found[second.ID].Label, findErr)
}

func TestARowIsChangedAndDeletedByItsTextID(t *testing.T) {
	table := orders(t)
	changed, changeErr := table.Change(t.Context(), first.ID, func(order *Order) error {
		order.Label = "B-1"

		return nil
	})
	deleteErr := table.Delete(t.Context(), first.ID)
	_, findErr := table.Find(t.Context(), first.ID)

	expect(t, "B-1 <nil> <nil>", changed.Label, changeErr, deleteErr)
	expect(t, "Nothing in orders has the id "+string(first.ID)+".", findErr)
}

func TestAnIDOrAValueThatAnotherRowHasIsTaken(t *testing.T) {
	table := orders(t)

	for field, taken := range map[string]Order{
		"id":    {ID: first.ID, Label: "A-9"},
		"label": {ID: second.ID, Label: first.Label},
	} {
		_, err := table.Create(t.Context(), taken)

		if held, ok := errors.AsType[*domain.TakenError](err); !ok || held.Field != field {
			t.Errorf("Create = %v, want the field %s taken", err, field)
		}
	}
}

func TestARowWithoutItsTextIDIsRefused(t *testing.T) {
	table := orders(t)

	for _, values := range []any{Order{Label: "A-9"}, struct {
		Label string `json:"label"`
	}{"A-9"}} {
		_, err := table.Create(t.Context(), values)
		expect(t, "store: a new row of orders needs its id, a text", err)
	}

	_, err := table.Create(canceled(t), second)
	expect(t, "context canceled", err)
}
