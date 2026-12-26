package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v2/store"
)

// moment is long enough for a write to ask for its turn.
const moment = 20 * time.Millisecond

const insertUser = "INSERT INTO users (name, email) VALUES (?, ?)"

// waysToWrite store a user, each in one of the ways of a project.
var waysToWrite = []func(ctx context.Context, storage *store.Storage, name string) error{
	func(ctx context.Context, storage *store.Storage, name string) error {
		_, err := store.NewTable[User](storage).Create(ctx, named(name))

		return err
	},
	func(ctx context.Context, storage *store.Storage, name string) error {
		_, err := storage.Connection(ctx).ExecContext(ctx, insertUser, name, name)

		return err
	},
	func(ctx context.Context, storage *store.Storage, name string) error {
		var id int

		return storage.Connection(ctx).QueryRowContext(ctx, insertUser+" RETURNING id", name, name).Scan(&id)
	},
	func(ctx context.Context, storage *store.Storage, name string) error {
		rows, err := storage.Connection(ctx).QueryContext(ctx, insertUser+" RETURNING id", name, name)
		if err != nil {
			return err
		}

		return errors.Join(rows.Close(), rows.Err())
	},
	func(ctx context.Context, storage *store.Storage, name string) error {
		return storage.Transaction(ctx, func(ctx context.Context) error {
			_, err := store.NewTable[User](storage).Create(ctx, named(name))

			return err
		})
	},
}

// held runs the work while a transaction holds the database.
func held(t *testing.T, storage *store.Storage, work func()) {
	t.Helper()

	err := storage.Transaction(t.Context(), func(context.Context) error {
		work()

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// writeInOrder starts a write for each name, one after the other, and gives how to wait for them all.
func writeInOrder(t *testing.T, storage *store.Storage, names []string) (wait func()) {
	t.Helper()

	var writes sync.WaitGroup

	for i, name := range names {
		writes.Go(func() { expect(t, "<nil>", waysToWrite[i%len(waysToWrite)](t.Context(), storage, name)) })
		time.Sleep(moment)
	}

	return writes.Wait
}

// numbered are n names.
func numbered(n int) []string {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("user%02d", i)
	}

	return names
}

func TestTheWritesOfSQLiteRunInTheOrderOfTheirArrival(t *testing.T) {
	table, storage := users(t)
	names, wait := numbered(3*len(waysToWrite)), func() {}

	held(t, storage, func() { wait = writeInOrder(t, storage, names) })
	wait()

	found, err := table.Paginate(t.Context(), page, nil)
	written := make([]string, len(found.Entries))

	for i, user := range found.Entries {
		written[i] = user.Name
	}

	if err != nil || !slices.Equal(written, names) {
		t.Errorf("written %v, %v, want %v", written, err, names)
	}
}

func TestTheReadsFindAConnectionWhileWritesWait(t *testing.T) {
	db := openedDB(t, migratedURL(t, createUsers))
	db.SetMaxOpenConns(2)

	storage, wait := store.New(db), func() {}

	held(t, storage, func() {
		wait = writeInOrder(t, storage, numbered(len(waysToWrite)))

		ctx, stop := context.WithTimeout(t.Context(), time.Second)
		defer stop()

		expect(t, "[] 0 <nil>", namesOf(store.NewTable[User](storage).Paginate(ctx, page, nil)))
	})
	wait()
}

func TestAWriteThatLeftGivesItsTurnToTheNextOne(t *testing.T) {
	table, storage := users(t)

	held(t, storage, func() {
		for _, write := range waysToWrite {
			ctx, stop := context.WithTimeout(t.Context(), moment)
			expect(t, "context deadline exceeded", write(ctx, storage, "Ada"))
			stop()
		}
	})

	_, err := table.Create(t.Context(), named("Grace"))

	expect(t, "<nil> [Grace] 1 <nil>", err, namesOf(table.Paginate(t.Context(), page, nil)))
}

func TestAPanicInATransactionGivesItsTurnToTheNextWrite(t *testing.T) {
	table, storage := users(t)

	func() {
		defer func() { _ = recover() }()

		_ = storage.Transaction(t.Context(), func(context.Context) error { panic("stop") })
	}()

	ctx, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()

	_, err := table.Create(ctx, named("Ada"))

	expect(t, "<nil>", err)
}
