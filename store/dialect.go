package store

import (
	"slices"
	"strings"
)

// Dialect is the SQL that differs between the databases, as database.Open gives it: database.SQLite,
// database.Postgres or database.MySQL.
type Dialect interface {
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
}

// quote quotes a snake_case column name for the dialect.
func (t sqlTable) quote(column string) string {
	return t.dialect.Quote(column)
}

// idIs is the condition on the id of a row.
func (t sqlTable) idIs() string {
	return "id = " + t.idParameter()
}

// idParameter is the parameter of an id, written ? until placeholders numbers it.
func (t sqlTable) idParameter() string {
	return t.dialect.IDParameter("?")
}

// table is the quoted name of the table, so that a table may bear a reserved word, such as keys or values.
func (t sqlTable) table() string {
	return t.dialect.Quote(t.name)
}

// placeholders turns each ? into the placeholder of the dialect: $1, $2... on PostgreSQL.
func (t sqlTable) placeholders(statement string) string {
	parts := strings.Split(statement, "?")

	var out strings.Builder

	out.WriteString(parts[0])

	for i, part := range parts[1:] {
		out.WriteString(t.dialect.Placeholder(i + 1))
		out.WriteString(part)
	}

	return out.String()
}

// writeError is the error of a failed write: ErrConflict when a constraint refused it.
func (t sqlTable) writeError(err error) error {
	if t.dialect.IsConstraintViolation(err) {
		return conflict(err)
	}

	return err
}

// parameterList is n parameters separated by commas: "?, ?, ?".
func parameterList(parameter string, n int) string {
	return strings.Join(slices.Repeat([]string{parameter}, n), ", ")
}
