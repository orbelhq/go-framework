package database

import (
	"errors"
	"fmt"
)

// readsOnly gives the statement that makes the server refuse the writes of a session.
var readsOnly = map[Dialect]string{
	Postgres: "SET default_transaction_read_only = on",
	MySQL:    "SET SESSION TRANSACTION READ ONLY",
}

// OpenReplica opens a replica of a database, as DATABASE_READ_URL gives it: a PostgreSQL or a MySQL server that follows
// the one of DATABASE_URL, whose dialect it has. Its sessions only read. Its connections open when a query needs them:
// a replica that is down stops the queries that read it, not the start of the API.
func OpenReplica(dialect Dialect, replicaURL string, options ...Option) (*DB, error) {
	address, given, err := parseURL("DATABASE_READ_URL", replicaURL)
	if err != nil {
		return nil, err
	}

	readOnly, isServer := readsOnly[given]
	if given != dialect || !isServer {
		return nil, errors.New("orbel: DATABASE_READ_URL must name a server of the same database as DATABASE_URL, " +
			"PostgreSQL or MySQL")
	}

	limit := connectionLimit(given, address.Query(), chosen(options).statementTimeout)

	db, err := openPool(given.driver(), source(address, given, false),
		connector{setup: []string{limit, readOnly}, servers: &servers{}})
	if err != nil {
		return nil, fmt.Errorf("orbel: cannot open the replica of DATABASE_READ_URL: %w", err)
	}

	return &DB{DB: db, Dialect: given}, nil
}
