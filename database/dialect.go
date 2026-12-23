package database

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// Dialect is the SQL that differs between the databases: SQLite, PostgreSQL and MySQL. Open gives the dialect of
// DATABASE_URL; store.NewSQLStorage and Migrate take it.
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
	// IsConstraintViolation tells whether a write failed on a constraint: UNIQUE, foreign key or NOT NULL.
	IsConstraintViolation(err error) bool
	// CommitsDDL tells whether each CREATE, ALTER or DROP commits at once, even in a transaction.
	CommitsDDL() bool
}

// The dialects of the databases that Open knows.
var (
	SQLite   Dialect = sqlite{}
	Postgres Dialect = postgres{}
	MySQL    Dialect = mysql{}
)

type sqlite struct{}

// sqliteConstraint is SQLITE_CONSTRAINT, the primary result code of every constraint error of SQLite.
const sqliteConstraint = 19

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

func (sqlite) IsConstraintViolation(err error) bool {
	coded, ok := errors.AsType[codedError](err)

	return ok && coded.Code()&0xff == sqliteConstraint
}

type postgres struct{}

// stateError is a PostgreSQL error, which gives its SQLSTATE.
type stateError interface {
	error
	SQLState() string
}

func (postgres) Name() string                   { return "postgres" }
func (postgres) Placeholder(n int) string       { return "$" + strconv.Itoa(n) }
func (postgres) Quote(identifier string) string { return doubleQuoted(identifier) }
func (postgres) ReturnsID() bool                { return true }
func (postgres) CommitsDDL() bool               { return false }

// LockClause locks the rows that a SELECT reads until the end of the transaction, for store.Table.Lock.
func (postgres) LockClause() string { return " FOR UPDATE" }

// IDParameter reads the id as a BIGINT, so that an id too large for an INTEGER column, such as /users/9999999999,
// finds no row instead of failing.
func (postgres) IDParameter(placeholder string) string { return "CAST(" + placeholder + " AS BIGINT)" }

func (postgres) IsConstraintViolation(err error) bool {
	state, ok := errors.AsType[stateError](err)

	return ok && strings.HasPrefix(state.SQLState(), "23")
}

type mysql struct{}

// mysqlConstraint matches the message of a MySQL error of SQLSTATE class 23: "Error 1062 (23000): Duplicate entry".
// The core does not import the MySQL driver, whose error type gives the SQLSTATE in a field.
var mysqlConstraint = regexp.MustCompile(`^Error \d+ \(23\d{3}\)`)

func (mysql) Name() string                          { return "mysql" }
func (mysql) Placeholder(int) string                { return "?" }
func (mysql) Quote(identifier string) string        { return "`" + identifier + "`" }
func (mysql) IDParameter(placeholder string) string { return placeholder }
func (mysql) ReturnsID() bool                       { return false }
func (mysql) CommitsDDL() bool                      { return true }

// LockClause locks the rows that a SELECT reads until the end of the transaction, for store.Table.Lock.
func (mysql) LockClause() string { return " FOR UPDATE" }

func (mysql) IsConstraintViolation(err error) bool {
	return mysqlConstraint.MatchString(err.Error())
}

// doubleQuoted is the identifier quoted as standard SQL quotes it.
func doubleQuoted(identifier string) string {
	return `"` + identifier + `"`
}
