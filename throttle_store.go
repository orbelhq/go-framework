package orbel

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/orbelhq/go-framework/v2/database"
	"github.com/orbelhq/go-framework/v2/store"
)

// RateCounter counts the requests of every Throttle in a store that the instances of the API share. Call it before the
// first Throttle:
//
//	app.RateCounter(orbel.NewDatabaseCounter(app))
//	app.Use(app.Throttle(60, time.Minute))
//
// It replaces Config.RateCounter. The server does not start while the counter fails, and GET /ready answers 503, once
// the API has a Throttle: its requests would answer 500.
func (a *App) RateCounter(counter RateCounter) {
	a.mustDeclare("RateCounter")

	if a.throttles > 0 {
		a.refuse("call RateCounter before the first Throttle, which counts elsewhere")
	}

	a.config.RateCounter = counter
	a.checks = append(a.checks, a.checkCounter)
}

// DatabaseCounter counts in the database of the API, for the instances that share it. Its table is one of your
// migrations, the same for SQLite, PostgreSQL and MySQL:
//
//	CREATE TABLE counters (id VARCHAR(64) PRIMARY KEY, hits BIGINT NOT NULL, expires_at BIGINT NOT NULL);
//	CREATE INDEX counters_expires_at ON counters (expires_at);
//
// Each count writes a row, and a client has one for each window. Run deletes those of the windows that ended every
// hour, and so does orbel cache prune. Beyond 100,000 clients in a window, each instance counts the new ones by
// network, as the counter in memory does: that bounds the rows of a window too. Give it as it is: within a counter of
// yours, it is neither bounded nor pruned.
type DatabaseCounter struct {
	storage *store.Storage
	db      *database.DB
}

// NewDatabaseCounter returns the counter of the database of the API, to give to app.RateCounter.
func NewDatabaseCounter(app *App) *DatabaseCounter {
	return &DatabaseCounter{storage: app.storage, db: app.db}
}

// Hit adds a request of key to the current window, and returns the requests of key in it. The window is a part of the
// id of the row: an instance whose clock is late counts in the window before, and never starts the count of the others
// again.
func (d *DatabaseCounter) Hit(ctx context.Context, key string, window time.Duration) (int, error) {
	current := time.Now().UnixNano() / int64(window)
	id := rowID(key + "." + window.String() + "." + strconv.FormatInt(current, 10))
	end := time.Unix(0, (current+1)*int64(window)).Unix()

	var hits int

	// The row stays held from its change to its read: two requests never read the same count.
	err := d.storage.Transaction(ctx, func(ctx context.Context) error {
		connection := d.storage.Connection(ctx)
		if _, err := connection.ExecContext(ctx, d.addition(), id, end); err != nil {
			return err
		}

		return connection.QueryRowContext(ctx, "SELECT hits FROM counters WHERE id = "+d.db.Dialect.Placeholder(1), id).
			Scan(&hits)
	})

	return hits, err
}

// addition is the statement that writes the first request of a row, or adds one to it.
func (d *DatabaseCounter) addition() string {
	return fmt.Sprintf("INSERT INTO counters (id, hits, expires_at) VALUES (%s, 1, %s) %s",
		d.db.Dialect.Placeholder(1), d.db.Dialect.Placeholder(2),
		database.OnConflict(d.db.Dialect, "id", "hits = counters.hits + 1"))
}

// DeleteExpired deletes the rows of the windows that ended.
func (d *DatabaseCounter) DeleteExpired(ctx context.Context) error {
	return deleteExpired(ctx, d.db, "DELETE FROM counters WHERE expires_at <= "+d.db.Dialect.Placeholder(1))
}

// boundedCounter counts the requests of one Throttle in the database, under the names that a memory counter gives to
// its clients: a flood of addresses cannot grow the table without end.
type boundedCounter struct {
	names  *memoryCounter
	shared *DatabaseCounter
}

func (b *boundedCounter) Hit(ctx context.Context, key string, window time.Duration) (int, error) {
	name, _ := b.names.count(key, window)

	return b.shared.Hit(ctx, name, window)
}

// checkCounter tells whether the counter that the throttles share answers: each of their requests would fail.
func (a *App) checkCounter(ctx context.Context) error {
	if a.throttles == 0 {
		return nil
	}

	if _, err := a.config.RateCounter.Hit(ctx, "orbel.ready", time.Minute); err != nil {
		return fmt.Errorf("the counter of Throttle: %w", err)
	}

	return nil
}

// pruneCounter deletes the counts of the windows that ended, when they are in the database.
func (a *App) pruneCounter(ctx context.Context) error {
	if counter, ok := a.config.RateCounter.(*DatabaseCounter); ok {
		return counter.DeleteExpired(ctx)
	}

	return nil
}
