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
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// schemes gives the dialect of each scheme of DATABASE_URL.
var schemes = map[string]Dialect{"sqlite": SQLite, "postgres": Postgres, "postgresql": Postgres, "mysql": MySQL}

// drivers gives the database/sql driver of each dialect.
var drivers = map[Dialect]string{SQLite: "sqlite", Postgres: "pgx", MySQL: "mysql"}

// DB is a database with its dialect.
type DB struct {
	*sql.DB
	Dialect Dialect
	turns   turns
}

// Open connects to the database of a URL, as DATABASE_URL gives it:
//
//	sqlite:storage/database.sqlite
//	postgres://user:password@localhost:5432/shop?sslmode=disable
//	mysql://user:password@localhost:3306/shop
//
// It checks that the database answers, so that a wrong URL or a database that is down stops the API when it starts.
// On MySQL a query runs one statement: a query built from user input by mistake can never stack a second one.
// On SQLite the foreign keys are on, the journal is a WAL, so that a read never waits for a write, and a write waits up
// to 5 seconds for the lock of another writer, unless the URL sets those pragmas:
// sqlite:shop.sqlite?_pragma=foreign_keys(0) turns the keys off. A transaction takes the lock of the writers as it
// begins.
func Open(ctx context.Context, databaseURL string, options ...Option) (*DB, error) {
	return open(ctx, databaseURL, false, options)
}

// OpenForMigrations is Open for orbel migrate: on MySQL a query may run several statements, as a migration file
// does. It sets no statement limit, so a long index build is not cut. Close it once the migrations are applied.
func OpenForMigrations(ctx context.Context, databaseURL string) (*DB, error) {
	return open(ctx, databaseURL, true, nil)
}

// Option configures Open.
type Option func(*settings)

// settings are the choices of Open beyond the URL.
type settings struct {
	statementTimeout time.Duration
}

// StatementTimeout makes PostgreSQL and MySQL stop a statement that runs for longer, or that waits that long for a
// lock; 0 sets no limit, and SQLite ignores it. The server applies it: one that is frozen does not, and only the
// context of the call ends the wait. MySQL stops a SELECT and the wait for a row, not a change that runs, which MariaDB
// stops too. A limit that the URL sets wins, and on PostgreSQL that of the role or of the database. Behind a PgBouncer
// that pools transactions, a connection of the server changes hands: set the limit on the role instead.
func StatementTimeout(timeout time.Duration) Option {
	return func(s *settings) { s.statementTimeout = timeout }
}

// chosen are the settings that the options give.
func chosen(options []Option) settings {
	var given settings
	for _, option := range options {
		option(&given)
	}

	return given
}

func open(ctx context.Context, databaseURL string, statements bool, options []Option) (*DB, error) {
	address, dialect, err := parseURL("DATABASE_URL", databaseURL)
	if err != nil {
		return nil, err
	}

	if err := makeFolder(address, dialect); err != nil {
		return nil, err
	}

	limit := connectionLimit(dialect, address.Query(), chosen(options).statementTimeout)

	db, err := connect(ctx, drivers[dialect], source(address, dialect, statements), limit)
	if err != nil {
		return nil, err
	}

	return &DB{DB: db, Dialect: dialect, turns: turnsOf(dialect)}, nil
}

// makeFolder makes the folder of a SQLite file, storage/ in a new clone, which SQLite does not.
func makeFolder(address *url.URL, dialect Dialect) error {
	if dialect != SQLite {
		return nil
	}

	return os.MkdirAll(filepath.Dir(sqlitePath(address)), 0o750)
}

// sqlitePath is the path of the file of a SQLite URL.
func sqlitePath(address *url.URL) string {
	return strings.TrimPrefix(address.Opaque+address.Path, "//")
}

// parseURL reads the URL that a setting gives, and the dialect of its scheme. Its error leaves out that of net/url,
// which quotes the URL and its password.
func parseURL(setting, databaseURL string) (*url.URL, Dialect, error) {
	address, err := url.Parse(databaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("orbel: %s is not a URL: check its port, "+
			"and percent-encode the special characters of its password, such as %%25 for %%", setting)
	}

	dialect, ok := schemes[address.Scheme]
	if !ok {
		const known = "sqlite:, postgres:// or mysql://"

		return nil, nil, fmt.Errorf("orbel: %s starts with %s, not %q", setting, known, address.Scheme+":")
	}

	return address, dialect, nil
}

// DialectOf is the dialect of a DATABASE_URL, read without connecting to the database.
func DialectOf(databaseURL string) (Dialect, error) {
	_, dialect, err := parseURL("DATABASE_URL", databaseURL)

	return dialect, err
}

// connect opens the data source with the driver, and checks that the database answers. Every connection of the pool
// runs limit as it opens, so the statement timeout holds for all of them.
func connect(ctx context.Context, driver, source, limit string) (*sql.DB, error) {
	db, err := openPool(driver, source, connector{setup: []string{limit}, servers: &servers{isMain: true}})
	if err != nil {
		return nil, fmt.Errorf("orbel: %w: import the %s driver in the project", err, driver)
	}

	if err := firstAnswer(ctx, db); err != nil {
		return nil, errors.Join(fmt.Errorf("orbel: the database of DATABASE_URL does not answer: %w", err), db.Close())
	}

	return db, nil
}

// lockWait is how long a connection waits for a lock of SQLite.
const lockWait = 5 * time.Second

// firstAnswer checks that the database answers. SQLite refuses at once, without the wait of busy_timeout, some of the
// processes that ask for the WAL of a new file together: they ask again.
func firstAnswer(ctx context.Context, db *sql.DB) error {
	deadline := time.Now().Add(lockWait)

	err := db.PingContext(ctx)
	for SQLite.IsBusy(err) && ctx.Err() == nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)

		err = db.PingContext(ctx)
	}

	return err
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

// sqliteDefaults are the pragmas of a SQLite connection unless DATABASE_URL sets them: wait up to 5 seconds for the
// lock of another writer rather than fail at once with SQLITE_BUSY, read while another writes, and enforce the foreign
// keys, which SQLite leaves off. sqlite:shop.sqlite?_pragma=foreign_keys(0) turns them off.
var sqliteDefaults = []string{"busy_timeout(5000)", "foreign_keys(1)", "journal_mode(WAL)"}

// sqliteSettings are the settings of the driver: a transaction takes the lock of the writers as it begins, so that what
// it reads is still true when it writes, and a date is written as SQLite reads it.
const sqliteSettings = "&_txlock=immediate&_time_format=sqlite"

// sqliteSource is the file of the database, with the pragmas of DATABASE_URL and the defaults it does not set.
func sqliteSource(address *url.URL) string {
	query, set := address.RawQuery, address.Query()["_pragma"]

	for _, pragma := range sqliteDefaults {
		query = withPragma(query, set, pragma)
	}

	return sqlitePath(address) + "?" + query + sqliteSettings
}

// withPragma adds the pragma to the query, unless the pragmas of the URL already set it.
func withPragma(query string, set []string, pragma string) string {
	if slices.ContainsFunc(set, func(given string) bool { return pragmaName(given) == pragmaName(pragma) }) {
		return query
	}

	return strings.TrimPrefix(query+"&_pragma="+pragma, "&")
}

// pragmaName is the name of a pragma of the URL that sets a value: foreign_keys of foreign_keys(1), of FOREIGN_KEYS = 1
// or of main.foreign_keys(0). A pragma that only reads, foreign_keys, sets nothing: its name is "".
func pragmaName(pragma string) string {
	end := strings.IndexAny(pragma, "(=")
	if end < 0 {
		return ""
	}

	name := pragma[:end]

	return strings.ToLower(strings.TrimSpace(name[strings.LastIndexByte(name, '.')+1:]))
}

// mysqlSource is user:password@tcp(host:3306)/name?parseTime=true, with the query of the URL.
func mysqlSource(address *url.URL, statements bool) string {
	query := address.Query()
	query.Set("parseTime", "true")
	query.Set("multiStatements", strconv.FormatBool(statements))

	return fmt.Sprintf("%s@tcp(%s)%s?%s", credentials(address.User), mysqlHost(address), address.Path, query.Encode())
}

// mysqlHost is the host and port of the URL, on port 3306 when it has none.
func mysqlHost(address *url.URL) string {
	if address.Port() == "" {
		return net.JoinHostPort(address.Hostname(), "3306")
	}

	return address.Host
}

// credentials is user, or user:password, of the URL.
func credentials(user *url.Userinfo) string {
	password, ok := user.Password()
	if !ok {
		return user.Username()
	}

	return user.Username() + ":" + password
}
