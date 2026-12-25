package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/orbelhq/go-framework/v3/store"
)

const refusedByAReplica = "store: a replica only reads: write with the storage that it comes from"

// copied is a storage that holds ada, whose replica did not get this row yet.
func copied(t *testing.T) *store.Storage {
	t.Helper()

	url := migratedURL(t, createUsers)
	storage := store.NewWithReplica(openedDB(t, url), openedDB(t, migratedURL(t, createUsers)))

	if _, err := store.NewTable[User](storage).Create(t.Context(), named("ada")); err != nil {
		t.Fatal(err)
	}

	return storage
}

func TestAReplicaIsReadOnlyWhenTheCodeAsksForIt(t *testing.T) {
	storage := copied(t)
	table, late := store.NewTable[User](storage), store.NewTable[User](storage.Replica())

	expect(t, "[ada] 1 <nil>", namesOf(table.Paginate(t.Context(), page, nil)))
	expect(t, "[] 0 <nil>", namesOf(late.Paginate(t.Context(), page, nil)))
	expect(t, "true", storage.Replica().Replica() == storage.Replica())
}

func TestAReplicaIsTheDatabaseItselfWithoutOne(t *testing.T) {
	_, storage := users(t, "ada")
	table := store.NewTable[User](storage.Replica())

	expect(t, "[ada] 1 <nil>", namesOf(table.Paginate(t.Context(), page, nil)))
}

func TestAReplicaReadsInTheTransactionOfItsDatabase(t *testing.T) {
	storage := copied(t)
	late := store.NewTable[User](storage.Replica())

	err := storage.Transaction(t.Context(), func(ctx context.Context) error {
		expect(t, "[ada] 1 <nil>", namesOf(late.Paginate(ctx, page, nil)))

		_, err := storage.Replica().Connection(ctx).ExecContext(ctx, "DELETE FROM users")

		return err
	})

	expect(t, refusedByAReplica, err)
}

func TestAReplicaRefusesEveryWrite(t *testing.T) {
	_, storage := users(t, "ada")
	replica := storage.Replica()
	table := store.NewTable[User](replica)

	_, created := table.Create(t.Context(), named("grace"))
	_, updated := table.Update(t.Context(), 1, updateParams{})
	_, changed := table.Change(t.Context(), 1, (*User).Deactivate)
	_, executed := replica.Connection(t.Context()).ExecContext(t.Context(), "DELETE FROM users")
	began := replica.Transaction(t.Context(), func(context.Context) error { return errors.New("the work ran") })

	for _, err := range []error{created, updated, changed, table.Delete(t.Context(), 1), executed, began} {
		expect(t, refusedByAReplica, err)
	}

	expect(t, "[ada] 1 <nil>", namesOf(table.Paginate(t.Context(), page, nil)))
}
