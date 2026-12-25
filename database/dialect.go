package database

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Dialect is the SQL that differs between the databases: SQLite, PostgreSQL and MySQL, whose dialect MariaDB has too.
// Open gives the dialect of DATABASE_URL.
//
// Only the dialects of the core, SQLite, Postgres and MySQL, implement it: driver keeps it closed, so that a new method
// breaks no project.
type Dialect interface {
	// Name is sqlite, postgres or mysql, the scheme of DATABASE_URL.
	Name() string
	// Placeholder is the parameter n of a statement, counted from 1: ? or $1.
	Placeholder(n int) string
	// Quote quotes an identifier, so that a column may bear a reserved word, such as rank or order.
	Quote(identifier string) string
	// IDParameter is the parameter of an id, given as a placeholder.
	IDParameter(placeholder string) string
	// ReturnsID tells whether INSERT ... RETURNING id gives the id of a new row, rather than the last insert id.
	ReturnsID() bool
	// LockRow is the end of the SELECT that holds its rows until the end of the transaction.
	LockRow() string
	// OnConflict is the end of an INSERT whose row may be there already, with the same value in a unique column: the
	// assignments change that row, and without any, it stays as it is. The column and the assignments are SQL, written as
	// they are given: never a value of a client.
	//
	//	dialect.OnConflict("id", "count = "+dialect.Placeholder(3))
	OnConflict(column string, assignments ...string) string
	// IsConflict tells whether a write failed on what other rows hold: a unique value, or a foreign key.
	IsConflict(err error) bool
	// IsBusy tells whether the database gave up a statement that changed nothing: a deadlock, a lock that another
	// transaction holds for too long, or its statement timeout.
	IsBusy(err error) bool
	// IsLost tells whether the connection broke before the answer, so that a write may be made or not.
	IsLost(err error) bool
	// IDType is the type of the id of a table, which the database numbers.
	IDType() string
	// TimeType is the type of a date with its time, which a time.Time reads and writes.
	TimeType() string
	// CommitsDDL tells whether each CREATE, ALTER or DROP commits at once, even in a transaction.
	CommitsDDL() bool
	// driver is the name of the database/sql driver that Open asks for.
	driver() string
}

// The dialects of the databases that Open knows.
var (
	SQLite   Dialect = sqlite{}
	Postgres Dialect = postgres{}
	MySQL    Dialect = mysql{}
)

// connectionLimit is the statement that gives a new connection its statement timeout, empty without one.
func connectionLimit(dialect Dialect, given url.Values, timeout time.Duration) string {
	switch {
	case timeout <= 0:
		return ""
	case dialect == Postgres:
		return postgresLimit(given, timeout)
	case dialect == MySQL:
		return mysqlLimit(given, timeout)
	default:
		return ""
	}
}

// postgresLimit sets the limit unless the URL, the role or the database gives one; 0 in the URL is a choice too.
func postgresLimit(given url.Values, timeout time.Duration) string {
	if given.Has("statement_timeout") {
		return ""
	}

	return fmt.Sprintf("SELECT set_config('statement_timeout', '%d', false) "+
		"WHERE current_setting('statement_timeout') = '0'", max(timeout.Milliseconds(), 1))
}

// mysqlLimit sets the limits of MySQL and MariaDB, each of which skips the comment of the other; one that the URL gives
// keeps its value. MySQL counts in milliseconds and stops a SELECT only, MariaDB in seconds and stops any statement.
func mysqlLimit(given url.Values, timeout time.Duration) string {
	limit := max(timeout, time.Millisecond)

	return fmt.Sprintf("SET %s /*!50708 , %s */ /*M!100100 , %s */",
		mysqlSetting(given, "innodb_lock_wait_timeout", math.Ceil(limit.Seconds())),
		mysqlSetting(given, "max_execution_time", float64(limit.Milliseconds())),
		mysqlSetting(given, "max_statement_time", limit.Seconds()))
}

// mysqlSetting gives a variable of the session its value, or the one it has when the URL sets it.
func mysqlSetting(given url.Values, name string, value float64) string {
	if given.Has(name) {
		return "SESSION " + name + " = @@SESSION." + name
	}

	return "SESSION " + name + " = " + strconv.FormatFloat(value, 'f', -1, 64)
}

type sqlite struct{}

// sqliteConflicts are the extended result codes of a foreign key, a primary key, a trigger, which RESTRICT is, and a
// unique value.
var sqliteConflicts = []int{787, 1555, 1811, 2067}

// codedError is a SQLite error, which gives its extended result code.
type codedError interface {
	error
	Code() int
}

func (sqlite) Name() string                          { return "sqlite" }
func (sqlite) Placeholder(int) string                { return "?" }
func (sqlite) Quote(identifier string) string        { return doubleQuoted(identifier) }
func (sqlite) IDParameter(placeholder string) string { return placeholder }
func (sqlite) ReturnsID() bool                       { return true }
func (sqlite) CommitsDDL() bool                      { return false }
func (sqlite) IDType() string                        { return "INTEGER PRIMARY KEY AUTOINCREMENT" }
func (sqlite) TimeType() string                      { return "DATETIME" }
func (sqlite) driver() string                        { return "sqlite" }

func (sqlite) OnConflict(column string, assignments ...string) string {
	return onConflict(column, strings.Join(assignments, ", "))
}

// LockRow is empty: a transaction of Open takes the only write lock of SQLite as it begins.
func (sqlite) LockRow() string { return "" }

func (sqlite) IsConflict(err error) bool {
	coded, ok := errors.AsType[codedError](err)

	return ok && slices.Contains(sqliteConflicts, coded.Code())
}

// IsBusy reads the primary code in the low byte: 5 is SQLITE_BUSY, whatever its extended code.
func (sqlite) IsBusy(err error) bool {
	coded, ok := errors.AsType[codedError](err)

	return ok && coded.Code()&0xff == 5
}

// IsLost is never true: SQLite is a file, without a connection.
func (sqlite) IsLost(error) bool { return false }

type postgres struct{}

// stateError is a PostgreSQL error, which gives its SQLSTATE.
type stateError interface {
	error
	SQLState() string
}

var (
	// postgresConflicts are the states restrict_violation, foreign_key_violation and unique_violation.
	postgresConflicts = []string{"23001", "23503", "23505"}
	// postgresBusy are the states serialization_failure, deadlock_detected, lock_not_available and query_canceled, which
	// statement_timeout gives.
	postgresBusy = []string{"40001", "40P01", "55P03", "57014"}
	// postgresLost are the states admin_shutdown and crash_shutdown.
	postgresLost = []string{"57P01", "57P02"}
)

func (postgres) Name() string                   { return "postgres" }
func (postgres) Placeholder(n int) string       { return "$" + strconv.Itoa(n) }
func (postgres) Quote(identifier string) string { return doubleQuoted(identifier) }
func (postgres) ReturnsID() bool                { return true }
func (postgres) CommitsDDL() bool               { return false }
func (postgres) IDType() string                 { return "BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY" }
func (postgres) TimeType() string               { return "TIMESTAMPTZ" }
func (postgres) LockRow() string                { return " FOR UPDATE" }
func (postgres) driver() string                 { return "pgx" }

func (postgres) OnConflict(column string, assignments ...string) string {
	return onConflict(column, strings.Join(assignments, ", "))
}

// IDParameter reads the id as a BIGINT, so that an id too large for an INTEGER column, such as /users/9999999999,
// finds no row instead of failing.
func (postgres) IDParameter(placeholder string) string { return "CAST(" + placeholder + " AS BIGINT)" }

func (postgres) IsConflict(err error) bool { return hasState(err, postgresConflicts) }
func (postgres) IsBusy(err error) bool     { return hasState(err, postgresBusy) }

// IsLost knows a statement of a closed connection by its message, which has no state: the core does not import the
// driver.
func (postgres) IsLost(err error) bool {
	return hasState(err, postgresLost) || strings.HasSuffix(err.Error(), "conn closed")
}

// hasState tells whether a PostgreSQL error has one of the states.
func hasState(err error, states []string) bool {
	state, ok := errors.AsType[stateError](err)

	return ok && slices.Contains(states, state.SQLState())
}

type mysql struct{}

// The errors of MySQL are known by their message, such as "Error 1062 (23000): Duplicate entry", even after the text of
// an error that wraps them: the core does not import the MySQL driver, whose error type gives the number in a field.
var (
	// mysqlConflict is a unique value, or a foreign key.
	mysqlConflict = regexp.MustCompile(`(^|: )Error (1062|1216|1217|1451|1452) \(`)
	// mysqlBusy is a lock that another transaction holds for too long, a deadlock, a SELECT past max_execution_time, and
	// on MariaDB a statement past max_statement_time, or a row that another transaction changed since this one began.
	mysqlBusy = regexp.MustCompile(`(^|: )Error (1020|1205|1213|1969|3024) \(`)
	// mysqlLost is a server that stops, or a connection that broke.
	mysqlLost = regexp.MustCompile(`(^|: )(Error 1053 \(|invalid connection$)`)
)

func (mysql) Name() string                          { return "mysql" }
func (mysql) Placeholder(int) string                { return "?" }
func (mysql) Quote(identifier string) string        { return "`" + identifier + "`" }
func (mysql) IDParameter(placeholder string) string { return placeholder }
func (mysql) ReturnsID() bool                       { return false }
func (mysql) CommitsDDL() bool                      { return true }
func (mysql) IDType() string                        { return "BIGINT AUTO_INCREMENT PRIMARY KEY" }
func (mysql) TimeType() string                      { return "DATETIME(6)" }
func (mysql) LockRow() string                       { return " FOR UPDATE" }
func (mysql) driver() string                        { return "mysql" }

// OnConflict gives the column its own value when nothing changes: MySQL has no DO NOTHING.
func (mysql) OnConflict(column string, assignments ...string) string {
	return "ON DUPLICATE KEY UPDATE " + cmp.Or(strings.Join(assignments, ", "), column+" = "+column)
}

func (mysql) IsConflict(err error) bool { return mysqlConflict.MatchString(err.Error()) }
func (mysql) IsBusy(err error) bool     { return mysqlBusy.MatchString(err.Error()) }
func (mysql) IsLost(err error) bool     { return mysqlLost.MatchString(err.Error()) }

// doubleQuoted is the identifier quoted as standard SQL quotes it.
func doubleQuoted(identifier string) string {
	return `"` + identifier + `"`
}

// onConflict is OnConflict as SQLite and PostgreSQL write it.
func onConflict(column, changes string) string {
	if changes == "" {
		return "ON CONFLICT (" + column + ") DO NOTHING"
	}

	return "ON CONFLICT (" + column + ") DO UPDATE SET " + changes
}
