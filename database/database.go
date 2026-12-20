// Package database opens the SQL database of the API with database/sql and applies the migrations of
// database/migrations. The project imports the driver it uses: modernc.org/sqlite, github.com/jackc/pgx/v5/stdlib
// or github.com/go-sql-driver/mysql.
package database

import (
	"database/sql"
	"fmt"
	"net"
	"net/url"

	"github.com/orbelhq/go-framework/config"
)

// drivers gives the database/sql driver of each DB_CONNECTION.
var drivers = map[string]string{"sqlite": "sqlite", "pgsql": "pgx", "mysql": "mysql"}

// Open connects with DB_CONNECTION (sqlite, pgsql or mysql), DB_DATABASE (the file of SQLite), DB_HOST, DB_PORT,
// DB_USERNAME and DB_PASSWORD. It returns the database and its dialect.
func Open(env config.Env) (*sql.DB, string, error) {
	dialect := env.Get("DB_CONNECTION", "sqlite")

	if dialect == "postgres" {
		dialect = "pgsql"
	}

	driver, ok := drivers[dialect]

	if !ok {
		return nil, "", fmt.Errorf("orbel: unknown DB_CONNECTION %q: use sqlite, pgsql or mysql", dialect)
	}

	db, err := sql.Open(driver, source(env, dialect))

	if err != nil {
		return nil, "", fmt.Errorf("orbel: %w: import the %s driver in cmd/api and cmd/orbel", err, driver)
	}

	return db, dialect, nil
}

// source is the data source name of the driver.
func source(env config.Env, dialect string) string {
	user, password := env.Get("DB_USERNAME", ""), env.Get("DB_PASSWORD", "")
	name := env.Get("DB_DATABASE", "orbel")

	switch dialect {
	case "pgsql":
		host := net.JoinHostPort(env.Get("DB_HOST", "127.0.0.1"), env.Get("DB_PORT", "5432"))
		address := url.URL{Scheme: "postgres", User: url.UserPassword(user, password), Host: host, Path: "/" + name}

		return address.String()
	case "mysql":
		host := net.JoinHostPort(env.Get("DB_HOST", "127.0.0.1"), env.Get("DB_PORT", "3306"))

		return fmt.Sprintf("%s:%s@tcp(%s)/%s?parseTime=true&multiStatements=true", user, password, host, name)
	default:
		return env.Get("DB_DATABASE", "storage/database.sqlite")
	}
}
