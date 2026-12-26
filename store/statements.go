package store

import (
	"context"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v2/database"
)

// rows is a table of the database, by its name.
type rows struct {
	storage *Storage
	name    string
	// isNumbered tells whether the database gives the ids.
	isNumbered bool
}

func (r rows) dialect() database.Dialect {
	return r.storage.db.Dialect
}

// table is the quoted name of the table, so that it may be a reserved word, such as keys.
func (r rows) table() string {
	return r.dialect().Quote(r.name)
}

// quoted are the names of columns, quoted.
func (r rows) quoted(names []string) []string {
	quoted := make([]string, len(names))

	for i, name := range names {
		quoted[i] = r.dialect().Quote(name)
	}

	return quoted
}

// numbered turns each ? of a statement into the placeholder of the dialect: $1, $2... on PostgreSQL.
func (r rows) numbered(statement string) string {
	parts := strings.Split(statement, "?")

	var out strings.Builder

	out.WriteString(parts[0])

	for i, part := range parts[1:] {
		out.WriteString(r.dialect().Placeholder(i + 1))
		out.WriteString(part)
	}

	return out.String()
}

// idIs is the condition on the id of a row, and idParameter its parameter.
func (r rows) idIs() string {
	return "id = " + r.idParameter()
}

func (r rows) idParameter() string {
	if !r.isNumbered {
		return "?"
	}

	return r.dialect().IDParameter("?")
}

// matching is the WHERE of the rows equal to every value, a nil one being NULL, which = never matches; and its
// arguments.
func (r rows) matching(where *row) (string, []any) {
	if len(where.columns) == 0 {
		return "", nil
	}

	conditions := r.quoted(where.columns)

	for i, value := range where.values {
		if value == nil {
			conditions[i] += " IS NULL"
		} else {
			conditions[i] += " = ?"
		}
	}

	args := slices.DeleteFunc(slices.Clone(where.values), func(value any) bool { return value == nil })

	return " WHERE " + strings.Join(conditions, " AND "), args
}

// sortedBy is the ORDER BY of a selection; the id breaks ties, so that the pages never repeat nor skip a row.
func (r rows) sortedBy(chosen selection) string {
	order := " ORDER BY " + r.dialect().Quote(chosen.sortColumn())

	if strings.HasPrefix(chosen.sort, "-") {
		order += " DESC"
	}

	if chosen.sortColumn() != "id" {
		order += ", id"
	}

	return order
}

// count is the number of rows equal to every value.
func (r rows) count(ctx context.Context, where *row) (int, error) {
	condition, args := r.matching(where)
	statement := r.numbered("SELECT COUNT(*) FROM " + r.table() + condition)

	var total int

	err := r.storage.Connection(ctx).QueryRowContext(ctx, statement, args...).Scan(&total)

	return total, err
}

// isHeld tells whether a row other than id holds the value of the column.
func (r rows) isHeld(ctx context.Context, holder row, id any) (bool, error) {
	condition, args := r.matching(&holder)
	statement := r.numbered("SELECT COUNT(*) FROM " + r.table() + condition + " AND id <> " + r.idParameter())

	var others int

	err := r.storage.Connection(ctx).QueryRowContext(ctx, statement, append(args, id)...).Scan(&others)

	return others > 0, err
}

// insert stores a row and returns its id: the one that it gives, or the number of the database.
func (r rows) insert(ctx context.Context, given *row) (any, error) {
	if r.isNumbered {
		return r.number(ctx, given)
	}

	whole := &row{columns: append([]string{"id"}, given.columns...), values: append([]any{given.id}, given.values...)}
	_, err := r.storage.Connection(ctx).ExecContext(ctx, r.numbered(r.insertion(whole)), whole.values...)

	return given.id, r.refusal(err)
}

// insertion is the INSERT of a row.
func (r rows) insertion(given *row) string {
	return "INSERT INTO " + r.table() + " (" + strings.Join(r.quoted(given.columns), ", ") + ") VALUES (" +
		repeated("?", len(given.columns)) + ")"
}

// number stores a row and returns the id that the database gave: RETURNING id, or the last insert id on MySQL.
func (r rows) number(ctx context.Context, given *row) (int, error) {
	statement := r.insertion(given)

	if !r.dialect().ReturnsID() {
		return r.insertThenAsk(ctx, statement, given.values)
	}

	var id int

	err := r.storage.write(ctx, func(on Connection) error {
		return on.QueryRowContext(ctx, r.numbered(statement+" RETURNING id"), given.values...).Scan(&id)
	})

	return id, r.refusal(err)
}

func (r rows) insertThenAsk(ctx context.Context, statement string, values []any) (int, error) {
	result, err := r.storage.Connection(ctx).ExecContext(ctx, statement, values...)
	if err != nil {
		return 0, r.refusal(err)
	}

	id, err := result.LastInsertId()

	return int(id), err
}

// update writes the values of a row; nothing for no value.
func (r rows) update(ctx context.Context, id any, given *row) error {
	if len(given.columns) == 0 {
		return nil
	}

	statement := "UPDATE " + r.table() + " SET " + strings.Join(r.quoted(given.columns), " = ?, ") + " = ? WHERE " +
		r.idIs()
	_, err := r.storage.Connection(ctx).ExecContext(ctx, r.numbered(statement), append(given.values, id)...)

	return r.refusal(err)
}

func (r rows) delete(ctx context.Context, id any) error {
	statement := r.numbered("DELETE FROM " + r.table() + " WHERE " + r.idIs())
	_, err := r.storage.Connection(ctx).ExecContext(ctx, statement, id)

	return r.refusal(err)
}

// repeated is n parameters separated by commas: "?, ?, ?".
func repeated(parameter string, n int) string {
	return strings.Join(slices.Repeat([]string{parameter}, n), ", ")
}
