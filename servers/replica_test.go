package servers_test

import (
	"os"
	"testing"

	"github.com/orbelhq/go-framework/v3/database"
	"github.com/orbelhq/go-framework/v3/store"
)

// replica is the server opened as the replica of itself.
func replica(t *testing.T, dialect database.Dialect) *database.DB {
	t.Helper()

	db, err := database.OpenReplica(dialect, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	return db
}

func TestTheServerRefusesAWriteThatAQueryHidesFromTheReplica(t *testing.T) {
	db := serverDB(t)
	storage := store.NewWithReplica(db, replica(t, db.Dialect)).Replica()

	written, err := storage.Connection(t.Context()).
		QueryContext(t.Context(), "INSERT INTO products (name) VALUES ('Jazz')")
	if err == nil {
		t.Errorf("a session of the replica writes: %v", written.Close())
	}

	if products, err := count(t, storage); err != nil || products != 0 {
		t.Errorf("the replica reads %d products, %v, want none", products, err)
	}
}

// count is the number of products that the storage reads.
func count(t *testing.T, storage *store.Storage) (int, error) {
	t.Helper()

	found, err := store.NewTable[Product](storage).Paginate(t.Context(), store.PageRequest{Number: 1, Size: 1}, nil)

	return found.Total, err
}
