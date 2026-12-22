package orbel

import (
	"errors"
	"fmt"

	"github.com/orbelhq/go-framework/config"
)

// defaultMaxConnections is the most connections to the database without DATABASE_MAX_CONNECTIONS.
const defaultMaxConnections = 25

// readDatabase reads STORAGE_DRIVER and DATABASE_MAX_CONNECTIONS.
func (c *Config) readDatabase(env config.Env) error {
	var err error

	c.StoreInDatabase, err = inDatabase(env.Get("STORAGE_DRIVER", "json"))
	if err != nil {
		return err
	}

	return c.readPool(env)
}

// readPool reads DATABASE_MAX_CONNECTIONS, a number of 1 or more.
func (c *Config) readPool(env config.Env) error {
	most, err := env.Int("DATABASE_MAX_CONNECTIONS", defaultMaxConnections)
	if err != nil {
		return err
	}

	if !isPool(most) {
		return fmt.Errorf("orbel: DATABASE_MAX_CONNECTIONS is a number of 1 or more, not %d", most)
	}

	c.DatabaseMaxConnections = most

	return nil
}

// isPool tells whether a number of connections can hold one; the 0 of a Config written by hand is its default.
func isPool(most int) bool {
	return most >= 1
}

// storageDrivers tell whether each STORAGE_DRIVER keeps the data in the database.
var storageDrivers = map[string]bool{"json": false, "database": true}

// inDatabase reads STORAGE_DRIVER: json or database.
func inDatabase(driver string) (bool, error) {
	database, known := storageDrivers[driver]
	if !known {
		return false, fmt.Errorf("orbel: STORAGE_DRIVER is json or database, not %q", driver)
	}

	return database, nil
}

// checkStorage tells whether a database storage has its database.
func (c Config) checkStorage() error {
	if c.StoreInDatabase && c.DatabaseURL == "" {
		return errors.New("orbel: StoreInDatabase (STORAGE_DRIVER=database) needs a DatabaseURL (DATABASE_URL)")
	}

	return nil
}

// checkPool tells whether the pool can hold a connection.
func (c Config) checkPool() error {
	if !isPool(c.DatabaseMaxConnections) {
		return fmt.Errorf("orbel: DatabaseMaxConnections must be 1 or more, not %d", c.DatabaseMaxConnections)
	}

	return nil
}
