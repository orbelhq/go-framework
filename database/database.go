// Package database opens the SQL database of the API with database/sql and applies the migrations of
// database/migrations. The project imports the driver it uses: modernc.org/sqlite, github.com/jackc/pgx/v5/stdlib
// or github.com/go-sql-driver/mysql.
package database

import (
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// drivers gives the database/sql driver of each dialect, the scheme of DATABASE_URL.
var drivers = map[string]string{"sqlite": "sqlite", "postgres": "pgx", "mysql": "mysql"}

// Open connects to the database of a URL, as DATABASE_URL gives it, and returns it with its dialect:
//
//	sqlite:storage/database.sqlite
//	postgres://user:password@localhost:5432/shop?sslmode=disable
//	mysql://user:password@localhost:3306/shop
//
// On MySQL a query runs one statement: a query built from user input by mistake can never stack a second one.
func Open(databaseURL string) (*sql.DB, string, error) {
	return open(databaseURL, false)
}

// OpenForMigrations is Open for orbel migrate: on MySQL a query may run several statements, as a migration file
// does. Close it once the migrations are applied.
func OpenForMigrations(databaseURL string) (*sql.DB, string, error) {
	return open(databaseURL, true)
}

func open(databaseURL string, statements bool) (*sql.DB, string, error) {
	address, err := url.Parse(databaseURL)

	if err != nil {
		return nil, "", fmt.Errorf("orbel: DATABASE_URL is not a URL: %w", err)
	}

	dialect := address.Scheme

	if dialect == "postgresql" {
		dialect = "postgres"
	}

	driver, ok := drivers[dialect]

	if !ok {
		const known = "sqlite:, postgres:// or mysql://"

		return nil, "", fmt.Errorf("orbel: DATABASE_URL starts with %s, not %q", known, address.Scheme+":")
	}

	db, err := sql.Open(driver, source(address, dialect, statements))

	if err != nil {
		return nil, "", fmt.Errorf("orbel: %w: import the %s driver in routes/api.go", err, driver)
	}

	return db, dialect, nil
}

// source is the data source name that the driver of the dialect reads; statements allows several statements in a
// query on MySQL.
func source(address *url.URL, dialect string, statements bool) string {
	switch dialect {
	case "postgres":
		return address.String()
	case "mysql":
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
