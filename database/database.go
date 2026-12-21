// Package database opens the SQL database of the API with database/sql and applies the migrations of
// database/migrations. The project imports the driver it uses: modernc.org/sqlite, github.com/jackc/pgx/v5/stdlib
// or github.com/go-sql-driver/mysql.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// schemes gives the dialect of each scheme of DATABASE_URL.
var schemes = map[string]Dialect{"sqlite": SQLite, "postgres": Postgres, "postgresql": Postgres, "mysql": MySQL}

// drivers gives the database/sql driver of each dialect.
var drivers = map[Dialect]string{SQLite: "sqlite", Postgres: "pgx", MySQL: "mysql"}

// Open connects to the database of a URL, as DATABASE_URL gives it, and returns it with its dialect:
//
//	sqlite:storage/database.sqlite
//	postgres://user:password@localhost:5432/shop?sslmode=disable
//	mysql://user:password@localhost:3306/shop
//
// It checks that the database answers, so that a wrong URL or a database that is down stops the API when it starts.
// On MySQL a query runs one statement: a query built from user input by mistake can never stack a second one.
func Open(ctx context.Context, databaseURL string) (*sql.DB, Dialect, error) {
	return open(ctx, databaseURL, false)
}

// OpenForMigrations is Open for orbel migrate: on MySQL a query may run several statements, as a migration file
// does. Close it once the migrations are applied.
func OpenForMigrations(ctx context.Context, databaseURL string) (*sql.DB, Dialect, error) {
	return open(ctx, databaseURL, true)
}

func open(ctx context.Context, databaseURL string, statements bool) (*sql.DB, Dialect, error) {
	address, err := url.Parse(databaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("orbel: DATABASE_URL is not a URL: %w", err)
	}

	dialect, ok := schemes[address.Scheme]

	if !ok {
		const known = "sqlite:, postgres:// or mysql://"

		return nil, nil, fmt.Errorf("orbel: DATABASE_URL starts with %s, not %q", known, address.Scheme+":")
	}

	db, err := sql.Open(drivers[dialect], source(address, dialect, statements))
	if err != nil {
		return nil, nil, fmt.Errorf("orbel: %w: import the %s driver in the project", err, drivers[dialect])
	}

	if err := db.PingContext(ctx); err != nil {
		return nil, nil, errors.Join(fmt.Errorf("orbel: the database of DATABASE_URL does not answer: %w", err), db.Close())
	}

	return db, dialect, nil
}

// source is the data source name that the driver of the dialect reads; statements allows several statements in a
// query on MySQL.
func source(address *url.URL, dialect Dialect, statements bool) string {
	switch dialect {
	case Postgres:
		return address.String()
	case MySQL:
		return mysqlSource(address, statements)
	}

	return sqliteSource(address)
}

// sqliteSource is the file of the database, waiting up to 5 seconds for the lock of another writer rather than
// failing at once with SQLITE_BUSY: concurrent requests write one after the other.
func sqliteSource(address *url.URL) string {
	query := address.RawQuery

	if !address.Query().Has("_pragma") {
		query = strings.TrimPrefix(query+"&_pragma=busy_timeout(5000)", "&")
	}

	return strings.TrimPrefix(address.Opaque+address.Path, "//") + "?" + query
}

// mysqlSource is user:password@tcp(host:3306)/name?parseTime=true, with the query of the URL.
func mysqlSource(address *url.URL, statements bool) string {
	host := address.Host

	if address.Port() == "" {
		host = net.JoinHostPort(address.Hostname(), "3306")
	}

	query := address.Query()
	query.Set("parseTime", "true")
	query.Set("multiStatements", strconv.FormatBool(statements))
	user := address.User.Username()

	if password, ok := address.User.Password(); ok {
		user += ":" + password
	}

	return fmt.Sprintf("%s@tcp(%s)%s?%s", user, host, address.Path, query.Encode())
}
