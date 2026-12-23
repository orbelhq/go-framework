package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/orbelhq/go-framework/v3/store"
)

var errStop = errors.New("stop")

func TestATransactionKeepsAllItsWritesOrNone(t *testing.T) {
	table, storage := users(t)

	kept := storage.Transaction(t.Context(), func(ctx context.Context) error {
		_, err := table.Create(ctx, named("Ada"))

		return errors.Join(err, storage.Transaction(ctx, func(ctx context.Context) error {
			_, err := table.Create(ctx, named("Grace"))

			return err
		}))
	})
	undone := storage.Transaction(t.Context(), func(ctx context.Context) error {
		_, err := table.Create(ctx, named("Linus"))

		return errors.Join(err, table.Delete(ctx, 1), errStop)
	})

	expect(t, "<nil> stop [Ada Grace] 2 <nil>", kept, undone, namesOf(table.Paginate(t.Context(), page, nil)))
}

func TestATransactionNeedsTheDatabase(t *testing.T) {
	_, storage := users(t)

	expect(t, "context canceled", storage.Transaction(canceled(t), func(context.Context) error { return nil }))
}

func TestAConflictInATransactionIsNotRunAgain(t *testing.T) {
	storage := migrated(t, "CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT UNIQUE, email TEXT, "+
		"active BOOLEAN, tags TEXT, seen_at DATETIME);")
	table := store.NewTable[User](storage)

	err := storage.Transaction(t.Context(), func(ctx context.Context) error {
		if _, err := table.Create(ctx, createParams{Name: "Ada", Email: "ada@example.com"}); err != nil {
			return err
		}

		_, err := table.Create(ctx, createParams{Name: "Ada", Email: "other@example.com"})

		return err
	})

	expect(t, "The request conflicts with what is stored.", err)
}

func TestASeederFillsATableAndCountsItsRows(t *testing.T) {
	table, storage := users(t)
	seeder := store.NewSeeder(storage)
	create := func(fake *store.Fake, n int) error {
		_, err := table.Create(t.Context(), createParams{Name: fake.Name(), Email: fake.Email(), Active: n == 1})

		return err
	}
	err := seeder.Add("users", 2, create)
	refused := seeder.Add("users", 1, func(*store.Fake, int) error { return errors.New("no more") })
	found, _ := table.Paginate(t.Context(), page, nil)

	expect(t, "<nil> no more 2 map[users:2] true", err, refused, found.Total, seeder.Counts(),
		seeder.Storage() == storage)
}
