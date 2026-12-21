package data

import (
	"strconv"
	"strings"
)

// quote quotes a snake_case column name for the dialect, so that a column may bear a reserved word, such as rank or
// order: `rank` on MySQL, "rank" elsewhere.
func (t sqlTable) quote(column string) string {
	if t.dialect == "mysql" {
		return "`" + column + "`"
	}

	return `"` + column + `"`
}

// idIs is the condition on the id of a row.
func (t sqlTable) idIs() string {
	return "id = " + t.idParameter()
}

// idParameter is the parameter of an id. PostgreSQL reads it as a BIGINT, so that an id too large for an INTEGER
// column, such as /users/9999999999, finds no row instead of failing.
func (t sqlTable) idParameter() string {
	if t.dialect == "postgres" {
		return "CAST(? AS BIGINT)"
	}

	return "?"
}

// placeholders turns each ? into $1, $2... on PostgreSQL.
func (t sqlTable) placeholders(statement string) string {
	if t.dialect != "postgres" {
		return statement
	}

	var out strings.Builder

	for i, part := range strings.Split(statement, "?") {
		if i > 0 {
			out.WriteString("$" + strconv.Itoa(i))
		}

		out.WriteString(part)
	}

	return out.String()
}
