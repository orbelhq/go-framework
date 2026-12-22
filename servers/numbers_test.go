package servers_test

import (
	"reflect"
	"testing"

	"github.com/orbelhq/go-framework/store"
)

// createCounters is a table with a signed BIGINT, which holds no integer beyond the largest int64.
var createCounters = map[string]string{
	"postgres": "CREATE TABLE counters (id SERIAL PRIMARY KEY, value BIGINT);",
	"mysql":    "CREATE TABLE counters (id INT AUTO_INCREMENT PRIMARY KEY, value BIGINT);",
}

// Counter is a row of a signed BIGINT that a uint64 field fills.
type Counter struct {
	ID    int    `json:"id"`
	Value uint64 `json:"value"`
}

// counterTable creates the table counters on the server and returns a store of it.
func counterTable(t *testing.T) *store.Table[Counter] {
	t.Helper()

	db, dialect := server(t)
	if _, err := db.ExecContext(t.Context(), createCounters[dialect.Name()]); err != nil {
		t.Fatal(err)
	}

	return store.NewTable[Counter](store.NewSQLStorage(db, dialect))
}

func TestASignedBigintColumnRefusesAnIntegerBeyondAnInt(t *testing.T) {
	counters := counterTable(t)
	_, err := counters.Create(t.Context(), Counter{Value: 1<<63 + 1})
	page, pageErr := counters.Paginate(t.Context(), store.PageRequest{Number: 1, Size: 10}, nil)

	if got := []any{err != nil, page.Total, pageErr}; !reflect.DeepEqual(got, []any{true, 0, nil}) {
		t.Errorf("Create of 2^63 + 1 failed, rows, error = %v, want an error and no row", got)
	}
}
