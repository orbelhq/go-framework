package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/internal/noun"
)

// sqlTable is a table of a SQL database, with an integer primary key "id".
type sqlTable struct {
	db      *sql.DB
	dialect string
	name    string
}

func (t sqlTable) Find(ctx context.Context, id int) (record, error) {
	rows, err := t.query(ctx, "SELECT * FROM "+t.name+" WHERE "+t.idIs(), id)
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

	in := strings.Repeat(", "+t.idParameter(), len(ids))[2:]
	args := make([]any, len(ids))

	for i, id := range ids {
		args[i] = id
	}

	return t.query(ctx, "SELECT * FROM "+t.name+" WHERE id IN ("+in+")", args...)
}

func (t sqlTable) Paginate(ctx context.Context, page Page, query map[string]any) (Paginated[record], error) {
	where, args, err := t.conditions(query)
	if err != nil {
		return Paginated[record]{}, err
	}

	var total int

	count := t.placeholders("SELECT COUNT(*) FROM " + t.name + where)

	if err := t.db.QueryRowContext(ctx, count, args...).Scan(&total); err != nil {
		return Paginated[record]{}, err
	}

	order, err := t.orderBy(query["sort"])
	if err != nil {
		return Paginated[record]{}, err
	}

	statement := "SELECT * FROM " + t.name + where + order + " LIMIT ? OFFSET ?"
	rows, err := t.query(ctx, statement, append(args, page.Size, page.Offset())...)
	if err != nil {
		return Paginated[record]{}, err
	}

	return Paginated[record]{Items: rows, Total: total, Page: page}, nil
}

func (t sqlTable) Insert(ctx context.Context, values record) (record, error) {
	columns, args, err := t.columnsOf(without(values, "id"))
	if err != nil {
		return nil, err
	}

	marks := strings.TrimSuffix(strings.Repeat("?, ", len(columns)), ", ")
	statement := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", t.name, strings.Join(columns, ", "), marks)
	id, err := t.insert(ctx, statement, args)
	if err != nil {
		return nil, writeError(err)
	}

	return t.Find(ctx, id)
}

func (t sqlTable) Update(ctx context.Context, id int, values record) (record, error) {
	columns, args, err := t.columnsOf(without(values, "id"))
	if err != nil {
		return nil, err
	}

	if len(columns) == 0 {
		return t.Find(ctx, id)
	}

	statement := "UPDATE " + t.name + " SET " + strings.Join(columns, " = ?, ") + " = ? WHERE " + t.idIs()

	if _, err := t.db.ExecContext(ctx, t.placeholders(statement), append(args, id)...); err != nil {
		return nil, writeError(err)
	}

	return t.Find(ctx, id)
}

func (t sqlTable) Delete(ctx context.Context, id int) (bool, error) {
	result, err := t.db.ExecContext(ctx, t.placeholders("DELETE FROM "+t.name+" WHERE "+t.idIs()), id)
	if err != nil {
		return false, err
	}

	count, err := result.RowsAffected()

	return count > 0, err
}

// insert runs the INSERT and returns the new id: RETURNING id, or the last insert id on MySQL.
func (t sqlTable) insert(ctx context.Context, statement string, args []any) (int, error) {
	if t.dialect == "mysql" {
		result, err := t.db.ExecContext(ctx, statement, args...)
		if err != nil {
			return 0, err
		}

		id, err := result.LastInsertId()

		return int(id), err
	}

	var id int

	return id, t.db.QueryRowContext(ctx, t.placeholders(statement+" RETURNING id"), args...).Scan(&id)
}

func (t sqlTable) query(ctx context.Context, statement string, args ...any) ([]record, error) {
	rows, err := t.db.QueryContext(ctx, t.placeholders(statement), args...)
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	return scanRows(rows)
}

func scanRows(rows *sql.Rows) ([]record, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	result := []record{}

	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))

		for i := range values {
			pointers[i] = &values[i]
		}

		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}

		result = append(result, toRow(columns, values))
	}

	return result, rows.Err()
}

// toRow keeps the values as JSON reads them: text for bytes, int for integers.
func toRow(columns []string, values []any) record {
	row := record{}

	for i, column := range columns {
		row[column] = scanned(values[i])
	}

	return row
}

// scanned is a value read from the database as a JSON table holds it: text as a string, and every integer, an
// int64 of SQLite or MySQL as an int32 of a PostgreSQL INTEGER, as an int.
func scanned(value any) any {
	if text, ok := value.([]byte); ok {
		return string(text)
	}

	if number := reflect.ValueOf(value); number.CanInt() {
		return int(number.Int())
	}

	return value
}

// conditions is the WHERE of the query: every field but sort must equal its value.
func (t sqlTable) conditions(query map[string]any) (string, []any, error) {
	columns, args, err := t.columnsOf(without(query, "sort"))
	if err != nil || len(columns) == 0 {
		return "", nil, err
	}

	return " WHERE " + strings.Join(columns, " = ? AND ") + " = ?", args, nil
}

func (t sqlTable) orderBy(sort any) (string, error) {
	name, _ := sort.(string)
	column, descending := strings.CutPrefix(name, "-")

	if column == "" {
		column = "id"
	}

	if !noun.IsSnake(column) {
		return "", fmt.Errorf("orbel: %q is not a valid column to sort by", column)
	}

	// The id breaks the ties, so that the pages of a sorted list never repeat nor skip a row.
	tieBreak := ", id"

	if column == "id" {
		tieBreak = ""
	}

	if descending {
		return " ORDER BY " + t.quote(column) + " DESC" + tieBreak, nil
	}

	return " ORDER BY " + t.quote(column) + tieBreak, nil
}

// columnsOf returns the quoted columns in name order with their values; a column name must be snake_case.
func (t sqlTable) columnsOf(values record) ([]string, []any, error) {
	columns := slices.Sorted(maps.Keys(values))
	args := make([]any, len(columns))

	for i, column := range columns {
		if !noun.IsSnake(column) {
			return nil, nil, fmt.Errorf("orbel: %q is not a valid column name", column)
		}

		columns[i], args[i] = t.quote(column), sqlValue(values[column])
	}

	return columns, args, nil
}

// sqlValue is the value a SQL column holds: a list or an object becomes its JSON text, the rest stays as it is.
// The values come from JSON, so they always encode.
func sqlValue(value any) any {
	switch value.(type) {
	case []any, map[string]any:
		content, _ := json.Marshal(value)

		return string(content)
	}

	return value
}
