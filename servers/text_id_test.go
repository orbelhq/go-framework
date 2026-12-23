package servers_test

import (
	"errors"
	"testing"

	"github.com/orbelhq/go-framework/v3/domain"
	"github.com/orbelhq/go-framework/v3/store"
)

// createShipments is a table whose id is a UUID that the domain gives.
var createShipments = map[string]string{
	"postgres": "CREATE TABLE shipments (id UUID PRIMARY KEY, label VARCHAR(80) NOT NULL UNIQUE)",
	"mysql":    "CREATE TABLE shipments (id CHAR(36) PRIMARY KEY, label VARCHAR(80) NOT NULL UNIQUE)",
}

// Shipment is a model whose id is a text.
type Shipment struct {
	ID    string `json:"id"`
	Label string `json:"label" store:"unique"`
}

const (
	sent    = "0195f3a0-0000-7000-8000-000000000001"
	planned = "0195f3a0-0000-7000-8000-000000000002"
)

// shipments is a table that holds one shipment.
func shipments(t *testing.T) *store.KeyedTable[Shipment, string] {
	t.Helper()

	db := server(t)
	if _, err := db.ExecContext(t.Context(), createShipments[db.Dialect.Name()]); err != nil {
		t.Fatal(err)
	}

	table := store.NewKeyedTable[Shipment, string](store.New(db))
	if _, err := table.Create(t.Context(), Shipment{sent, "A-1"}); err != nil {
		t.Fatal(err)
	}

	return table
}

func TestARowIsFoundAndChangedByItsUUID(t *testing.T) {
	table := shipments(t)
	changed, changeErr := table.Update(t.Context(), sent, Shipment{Label: "A-2"})
	found, findErr := table.FindMany(t.Context(), []string{sent, planned})
	deleteErr := table.Delete(t.Context(), sent)

	if err := errors.Join(changeErr, findErr, deleteErr); err != nil || changed.Label != "A-2" || len(found) != 1 {
		t.Errorf("changed %v, found %v, %v", changed, found, err)
	}
}

func TestAUUIDOrAValueThatAnotherRowHasIsTaken(t *testing.T) {
	table := shipments(t)

	for field, wrong := range map[string]Shipment{"id": {sent, "A-9"}, "label": {planned, "A-1"}} {
		_, err := table.Create(t.Context(), wrong)

		if taken, ok := errors.AsType[*domain.TakenError](err); !ok || taken.Field != field {
			t.Errorf("Create(%v) = %v, want the field %s taken", wrong, err, field)
		}
	}
}
