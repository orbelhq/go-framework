package orbel

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/orbelhq/go-framework/v2/config"
	"github.com/orbelhq/go-framework/v2/database"
)

// connectTimeout is how long New waits for the database to answer: a server that is down stops the start, it does
// not hang it.
const connectTimeout = 10 * time.Second

// The lifetimes of a connection of the pool: a database or a proxy that closes the connections it finds old or idle
// would otherwise hand a dead one to a request.
const (
	connectionLifetime = 30 * time.Minute
	connectionIdleTime = 5 * time.Minute
	// defaultDatabaseTimeout is the DatabaseTimeout of LoadConfig, under the default Timeouts.Write.
	defaultDatabaseTimeout = 30 * time.Second
)

// readDatabaseTimeout reads DATABASE_TIMEOUT, a number of seconds, 0 for no limit.
func (c *Config) readDatabaseTimeout(env config.Env) error {
	if env.Get("DATABASE_TIMEOUT", "") == "0" {
		return nil
	}

	timeout, err := readLifetime(env, "DATABASE_TIMEOUT", defaultDatabaseTimeout)
	c.DatabaseTimeout = timeout

	return err
}

// checkDatabaseTimeout refuses a negative timeout, which would set no limit.
func checkDatabaseTimeout(timeout time.Duration) error {
	if timeout < 0 {
		return fmt.Errorf("orbel: DatabaseTimeout must not be negative: %s", timeout)
	}

	return nil
}

// openDatabases opens the database of the configuration and its replica, which is the database itself without
// DATABASE_READ_URL.
func openDatabases(cfg Config) (db, replica *database.DB, err error) {
	db, err = openDatabase(cfg)
	if err != nil || cfg.DatabaseReadURL == "" {
		return db, db, err
	}

	replica, err = database.OpenReplica(db.Dialect, cfg.DatabaseReadURL, database.StatementTimeout(cfg.DatabaseTimeout))
	if err != nil {
		return nil, nil, errors.Join(err, db.Close())
	}

	limitPool(replica, cfg.DatabaseMaxConnections)

	return db, replica, nil
}

// openDatabase opens the database of the configuration, and stops when it does not answer within connectTimeout.
func openDatabase(cfg Config) (*database.DB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	defer cancel()

	db, err := database.Open(ctx, cfg.DatabaseURL, database.StatementTimeout(cfg.DatabaseTimeout))
	if err != nil {
		return nil, err
	}

	limitPool(db, cfg.DatabaseMaxConnections)

	return db, nil
}

// limitPool keeps at most that many connections open, all of them ready for the next request, and renews each one
// before a database or a proxy drops it.
func limitPool(db *database.DB, most int) {
	db.SetMaxOpenConns(most)
	db.SetMaxIdleConns(most)
	db.SetConnMaxLifetime(connectionLifetime)
	db.SetConnMaxIdleTime(connectionIdleTime)
}

// defaultMaxConnections is the most connections to the database without DATABASE_MAX_CONNECTIONS.
const defaultMaxConnections = 25

// readPool reads DATABASE_MAX_CONNECTIONS, a number of 1 or more.
func (c *Config) readPool(env config.Env) error {
	most, err := env.Int("DATABASE_MAX_CONNECTIONS", defaultMaxConnections)
	if err != nil {
		return err
	}

	// The 0 of a Config written by hand is its default: in the environment, it is a mistake.
	if most < 1 {
		return fmt.Errorf("orbel: DATABASE_MAX_CONNECTIONS is a number of 1 or more, not %d", most)
	}

	c.DatabaseMaxConnections = most

	return nil
}

// checkPool tells whether the pool can hold a connection.
func (c Config) checkPool() error {
	if c.DatabaseMaxConnections < 1 {
		return fmt.Errorf("orbel: DatabaseMaxConnections must be 1 or more, not %d", c.DatabaseMaxConnections)
	}

	return nil
}
