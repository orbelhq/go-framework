package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/internal/noun"
)

// sqlTable is a table of a SQL database, with an integer primary key "id".
type sqlTable struct {
	db      *sql.DB
	dialect Dialect
	name    string
}

func (t sqlTable) Find(ctx context.Context, id int) (record, error) {
	rows, err := t.query(ctx, "SELECT * FROM "+t.table()+" WHERE "+t.idIs(), id)

	if err != nil || len(rows) == 0 {
		return nil, err
	}

	return rows[0], nil
}

// FindMany reads the rows of the ids in one query.
func (t sqlTable) FindMany(ctx context.Context, ids []int) ([]record, error) {
	if len(ids) == 0 {
		return []record{}, nil
	}

	in := parameterList(t.idParameter(), len(ids))
	args := make([]any, len(ids))

	for i, id := range ids {
		args[i] = id
	}

	return t.query(ctx, "SELECT * FROM "+t.table()+" WHERE id IN ("+in+")", args...)
}

// Count returns the number of rows equal to every field of where.
func (t sqlTable) Count(ctx context.Context, where record) (int, error) {
	condition, args, err := t.conditions(where)

	if err != nil {
		return 0, err
	}

	var total int

	return total, t.db.QueryRowContext(ctx, t.placeholders("SELECT COUNT(*) FROM "+t.table()+condition), args...).
		Scan(&total)
}

// Select returns the rows of the query that the window holds, with no count.
func (t sqlTable) Select(ctx context.Context, q query, part window) ([]record, error) {
	condition, args, err := t.conditions(q.where)

	if err != nil {
		return nil, err
	}

	order, err := t.orderBy(q.sort)

	if err != nil {
		return nil, err
	}

	statement := "SELECT * FROM " + t.table() + condition + order + " LIMIT ? OFFSET ?"

	return t.query(ctx, statement, append(args, part.limit, part.offset)...)
}

// Unique tells whether no other row than id holds the value in the column. It reads two rows at most and counts
// nothing.
func (t sqlTable) Unique(ctx context.Context, column string, value any, id int) (bool, error) {
	rows, err := t.Select(ctx, query{where: record{column: value}}, window{limit: 2})

	return !slices.ContainsFunc(rows, func(row record) bool { return row["id"] != id }), err
}

func (t sqlTable) Insert(ctx context.Context, values record) (record, error) {
	columns, args, err := t.columnsOf(withoutID(values))

	if err != nil {
		return nil, err
	}

	id, err := t.insert(ctx, t.insertStatement(columns), args)

	if err != nil {
		return nil, t.writeError(err)
	}

	return t.Find(ctx, id)
}

func (t sqlTable) insertStatement(columns []string) string {
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", t.table(), strings.Join(columns, ", "),
		parameterList("?", len(columns)))
}

func (t sqlTable) Update(ctx context.Context, id int, values record) (record, error) {
	columns, args, err := t.columnsOf(withoutID(values))

	if err != nil {
		return nil, err
	}

	if err := t.set(ctx, id, columns, args); err != nil {
		return nil, t.writeError(err)
	}

	return t.Find(ctx, id)
}

// set writes the values of the columns in the row of the id; nothing for no column.
func (t sqlTable) set(ctx context.Context, id int, columns []string, args []any) error {
	if len(columns) == 0 {
		return nil
	}

	statement := "UPDATE " + t.table() + " SET " + strings.Join(columns, " = ?, ") + " = ? WHERE " + t.idIs()
	_, err := t.db.ExecContext(ctx, t.placeholders(statement), append(args, id)...)

	return err
}

func (t sqlTable) Delete(ctx context.Context, id int) (bool, error) {
	result, err := t.db.ExecContext(ctx, t.placeholders("DELETE FROM "+t.table()+" WHERE "+t.idIs()), id)

	if err != nil {
		return false, t.writeError(err)
	}

	count, err := result.RowsAffected()

	return count > 0, err
}

// insert runs the INSERT and returns the new id: RETURNING id, or the last insert id on MySQL.
func (t sqlTable) insert(ctx context.Context, statement string, args []any) (int, error) {
	if !t.dialect.ReturnsID() {
		return t.insertLastID(ctx, statement, args)
	}

	var id int

	return id, t.db.QueryRowContext(ctx, t.placeholders(statement+" RETURNING id"), args...).Scan(&id)
}

func (t sqlTable) insertLastID(ctx context.Context, statement string, args []any) (int, error) {
	result, err := t.db.ExecContext(ctx, t.placeholders(statement), args...)

	if err != nil {
		return 0, err
	}

	id, err := result.LastInsertId()

	return int(id), err
}

func (t sqlTable) query(ctx context.Context, statement string, args ...any) ([]record, error) {
	rows, err := t.db.QueryContext(ctx, t.placeholders(statement), args...)

	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	return scanRows(rows)
}

// conditions is the WHERE of the query: every field must equal its value, and a field whose value is nil be NULL,
// which = never matches.
func (t sqlTable) conditions(where record) (string, []any, error) {
	columns, args, err := t.columnsOf(where)
	if err != nil || len(columns) == 0 {
		return "", nil, err
	}

	return " WHERE " + strings.Join(comparisons(columns, args), " AND "), slices.DeleteFunc(args, isNil), nil
}

// comparisons is the SQL that compares each column with its value.
func comparisons(columns []string, args []any) []string {
	compared := make([]string, len(columns))

	for i, column := range columns {
		compared[i] = column + comparison(args[i])
	}

	return compared
}

// comparison is the SQL that compares a column with the value, given apart unless it is nil.
func comparison(value any) string {
	if isNil(value) {
		return " IS NULL"
	}

	return " = ?"
}

func isNil(value any) bool {
	return value == nil
}

func (t sqlTable) orderBy(sort string) (string, error) {
	column, descending := strings.CutPrefix(sort, "-")
	column = cmp.Or(column, "id")

	if !noun.IsSnake(column) {
		return "", fmt.Errorf("orbel: %q is not a valid column to sort by", column)
	}

	return " ORDER BY " + t.quote(column) + order(descending) + tieBreak(column), nil
}

// order is the SQL of the direction of a sort.
func order(descending bool) string {
	if descending {
		return " DESC"
	}

	return ""
}

// tieBreak orders by id after the column, so that the pages of a sorted list never repeat nor skip a row.
func tieBreak(column string) string {
	if column == "id" {
		return ""
	}

	return ", id"
}

// columnsOf returns the quoted columns in name order with their values; a column name must be snake_case.
func (t sqlTable) columnsOf(values record) ([]string, []any, error) {
	columns := slices.Sorted(maps.Keys(values))

	if i := slices.IndexFunc(columns, isNotSnake); i >= 0 {
		return nil, nil, fmt.Errorf("orbel: %q is not a valid column name", columns[i])
	}

	args := make([]any, len(columns))

	for i, column := range columns {
		columns[i], args[i] = t.quote(column), sqlValue(values[column])
	}

	return columns, args, nil
}

func isNotSnake(name string) bool {
	return !noun.IsSnake(name)
}

// sqlValue is the value a SQL column holds: a list or an object becomes its JSON text, a whole number beyond an int
// its exact digits, the rest stays as it is.
// The values come from JSON, so they always encode.
func sqlValue(value any) any {
	switch value := value.(type) {
	case []any, map[string]any:
		content, _ := json.Marshal(value)

		return string(content)
	case json.Number:
		return value.String()
	}

	return value
}
