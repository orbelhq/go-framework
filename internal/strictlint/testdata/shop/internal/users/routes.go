package users

import (
	"context"
	"fmt"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/database"
	"github.com/orbelhq/go-framework/v2/store"
)

type kept struct {
	storage *store.Storage
	any     any
}

type finder interface {
	Find(ctx context.Context, id int) (User, error)
}

func same[T any](value T) T { return value }

func pair[K, V any](key K, _ V) K { return key }

func several(_ string, storages ...*store.Storage) *Service { return NewService(storages[0]) }

func storageOf(app *orbel.App) *store.Storage { return app.Storage() }

func filled[T []any](app *orbel.App) T {
	return T{app.Storage()} // want: app.Storage() is used here
}

func hidden(app *orbel.App) any {
	return app.Storage() // want: app.Storage() is used here
}

// Routes gives the storage to the service, in each way that keeps its type.
func Routes(app *orbel.App) orbel.Routes {
	storage := app.Storage()
	given := kept{storage: storage}
	listed := []*store.Storage{(storage), app.Storage().Replica()}
	byName := map[string]*store.Storage{"one": given.storage}
	build := func(from *store.Storage) *Service { return NewService(from) }

	var other *store.Storage = store.New(app.DB())

	listed[0] = other
	listed = append(listed, other)
	other = app.Storage()
	nested := []*kept{{storage: other}}

	if app.ReplicaDB() != nil {
		build(byName["one"])
	}

	_ = several("", nested[0].storage, storageOf(app))
	_ = orbel.NewDatabaseSessions(app)
	_ = kept{storage, nil}

	return orbel.Routes{orbel.Get("/users", (&Handler{service: NewService(storage)}).List)}
}

// Around uses the tables itself, or hides them.
func Around(ctx context.Context, app *orbel.App) {
	_ = store.NewTable[User](app.Storage())          // want: store.NewTable[User](app.Storage()) opens the tables here
	_ = app.DB().PingContext(ctx)                    // want: opens the tables here
	_ = app.Storage().Transaction(ctx, nil)          // want: app.Storage().Transaction is used here
	begin := app.Storage().Transaction               // want: is used here
	_, _ = database.Status(ctx, app.DB(), "")        // want: app.DB() is used here
	_ = context.WithValue(ctx, limit, app.Storage()) // want: app.Storage() is used here
	_ = same(app.Storage())                          // want: is used here
	_ = same[any](app.Storage())                     // want: app.Storage() is used here
	_ = pair[any, int](app.Storage(), 1)             // want: app.Storage() is used here
	_ = any(app.Storage())                           // want: app.Storage() is used here
	_ = func() any { return app.Storage() }          // want: app.Storage() is used here
	_ = kept{any: app.Storage()}                     // want: app.Storage() is used here
	_ = kept{nil, app.Storage()}                     // want: app.Storage() is used here
	_ = []any{app.Storage()}                         // want: app.Storage() is used here
	_ = NewSearch(app.Storage())                     // want: NewSearch(app.Storage()) leads to the tables
	fmt.Println(app.Storage())                       // want: app.Storage() is used here

	var one any = app.Storage() // want: app.Storage() is used here

	var rows finder = NewSearchOf(app) // want: leads to the tables

	switch app.Storage() { // want: app.Storage() is used here
	}

	_, _, _ = begin, one, rows
}
