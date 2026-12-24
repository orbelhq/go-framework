package orbel

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/orbelhq/go-framework/v2/cache"
	"github.com/orbelhq/go-framework/v2/database"
	"github.com/orbelhq/go-framework/v2/store"
)

// SessionStore keeps the sessions for their time, under a key that is not their token. The cache of the API is one, in
// files of CachePath, for one instance; for several instances behind a load balancer, give App.SessionStore one that
// they share, NewDatabaseSessions or your own, such as Redis.
//
// It keeps each value until its time is over: one that drops them early may forget that a session has ended.
type SessionStore interface {
	// Get reads the JSON under key into target, a pointer, and tells whether there is a value, whose time is not over.
	Get(ctx context.Context, key string, target any) (bool, error)
	// Set keeps the JSON of value under key for ttl.
	Set(ctx context.Context, key string, value any, ttl time.Duration) error
	// Delete removes key and tells whether it was there: of the calls made at once, one gets true. In Redis, it is DEL,
	// which answers 1 or 0.
	Delete(ctx context.Context, key string) (bool, error)
}

// cachedSessions keeps the sessions in the cache of the API.
type cachedSessions struct{ *cache.Cache }

// Delete is the Take of the cache, which one of the calls made at once wins.
func (c cachedSessions) Delete(ctx context.Context, key string) (bool, error) {
	return c.Take(ctx, key)
}

// DatabaseSessions keeps the sessions in the database of the API, for the instances that share it. Its table is one of
// your migrations, the same for SQLite, PostgreSQL and MySQL:
//
//	CREATE TABLE sessions (id VARCHAR(64) PRIMARY KEY, content TEXT NOT NULL, expires_at BIGINT NOT NULL);
//	CREATE INDEX sessions_expires_at ON sessions (expires_at);
//
// An expired session opens nothing, but its row stays until DeleteExpired.
type DatabaseSessions struct {
	storage *store.Storage
	db      *database.DB
	dialect database.Dialect
}

// NewDatabaseSessions returns the sessions of the database of the API, to give to app.SessionStore.
func NewDatabaseSessions(app *App) *DatabaseSessions {
	return &DatabaseSessions{storage: app.storage, db: app.db, dialect: app.db.Dialect}
}

// Get reads the value of a key into target, and tells whether there is one that has not expired.
func (d *DatabaseSessions) Get(ctx context.Context, key string, target any) (bool, error) {
	statement := fmt.Sprintf("SELECT content FROM sessions WHERE id = %s AND expires_at > %s",
		d.dialect.Placeholder(1), d.dialect.Placeholder(2))

	var content []byte

	err := d.storage.Connection(ctx).QueryRowContext(ctx, statement, rowID(key), time.Now().Unix()).Scan(&content)
	if err != nil {
		return false, ignoreNoRow(err)
	}

	return true, json.Unmarshal(content, target)
}

// ignoreNoRow is the error, nil for a row that does not exist.
func ignoreNoRow(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	return err
}

// Set keeps the value under the key for ttl, in place of the one that was there.
func (d *DatabaseSessions) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	content, err := json.Marshal(value)
	if err != nil {
		return err
	}

	expires := time.Now().Add(ttl).Unix()

	return d.run(ctx, d.upsert(), rowID(key), string(content), expires, string(content), expires)
}

// upsert is the statement that writes a row, or replaces it.
func (d *DatabaseSessions) upsert() string {
	place := d.dialect.Placeholder
	replace := database.OnConflict(d.dialect, "id", "content = "+place(4), "expires_at = "+place(5))

	return fmt.Sprintf("INSERT INTO sessions (id, content, expires_at) VALUES (%s, %s, %s) %s",
		place(1), place(2), place(3), replace)
}

// Delete removes a key, and tells whether it was there.
func (d *DatabaseSessions) Delete(ctx context.Context, key string) (bool, error) {
	done, err := d.storage.Connection(ctx).
		ExecContext(ctx, "DELETE FROM sessions WHERE id = "+d.dialect.Placeholder(1), rowID(key))
	if err != nil {
		return false, err
	}

	deleted, err := done.RowsAffected()

	return deleted > 0, err
}

// DeleteExpired deletes the rows of the sessions whose time is over: do it now and then, on one instance or on each.
func (d *DatabaseSessions) DeleteExpired(ctx context.Context) error {
	return deleteExpired(ctx, d.db, "DELETE FROM sessions WHERE expires_at <= "+d.dialect.Placeholder(1))
}

// deleteExpired runs the statement that deletes the rows of a table expired by now, in a transaction of its own. READ
// COMMITTED locks only the rows that it deletes: by default, MySQL also locks what is around them, and the requests
// that write a row would wait for the end of a large purge.
func deleteExpired(ctx context.Context, db *database.DB, statement string) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}

	// Once committed, the rollback does nothing.
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, statement, time.Now().Unix()); err != nil {
		return err
	}

	return tx.Commit()
}

// run runs a statement for its effect.
func (d *DatabaseSessions) run(ctx context.Context, statement string, values ...any) error {
	_, err := d.storage.Connection(ctx).ExecContext(ctx, statement, values...)

	return err
}

// rowID is the digits of a hash, that every database compares alike, whatever its collation.
func rowID(key string) string {
	sum := sha256.Sum256([]byte(key))

	return hex.EncodeToString(sum[:])
}
