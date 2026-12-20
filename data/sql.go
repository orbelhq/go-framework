package data

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// sqlTable is a table of a SQL database, with an integer primary key "id".
type sqlTable struct {
	db      *sql.DB
	dialect string
	name    string
}

func (t sqlTable) Find(ctx context.Context, id int) (Row, error) {
	rows, err := t.query(ctx, "SELECT * FROM "+t.name+" WHERE id = ?", id)

	if err != nil || len(rows) == 0 {
		return nil, err
	}

	return rows[0], nil
}

func (t sqlTable) Paginate(ctx context.Context, page Page, query map[string]any) (Paginated[Row], error) {
	where, args, err := conditions(query)

	if err != nil {
		return Paginated[Row]{}, err
	}

	var total int

	count := t.placeholders("SELECT COUNT(*) FROM " + t.name + where)

	if err := t.db.QueryRowContext(ctx, count, args...).Scan(&total); err != nil {
		return Paginated[Row]{}, err
	}

	order, err := orderBy(query["sort"])

	if err != nil {
		return Paginated[Row]{}, err
	}

	statement := "SELECT * FROM " + t.name + where + order + " LIMIT ? OFFSET ?"
	rows, err := t.query(ctx, statement, append(args, page.Size, page.Offset())...)

	return Paginated[Row]{Items: rows, Total: total, Page: page}, err
}

func (t sqlTable) Insert(ctx context.Context, values Row) (Row, error) {
	columns, args, err := columnsOf(without(values, "id"))

	if err != nil {
		return nil, err
	}

	marks := strings.TrimSuffix(strings.Repeat("?, ", len(columns)), ", ")
	statement := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", t.name, strings.Join(columns, ", "), marks)
	id, err := t.insert(ctx, statement, args)

	if err != nil {
		return nil, err
	}

	return t.Find(ctx, id)
}

func (t sqlTable) Update(ctx context.Context, id int, values Row) (Row, error) {
	columns, args, err := columnsOf(without(values, "id"))

	if err != nil || len(columns) == 0 {
		return t.findAfter(ctx, id, err)
	}

	statement := "UPDATE " + t.name + " SET " + strings.Join(columns, " = ?, ") + " = ? WHERE id = ?"
	_, err = t.db.ExecContext(ctx, t.placeholders(statement), append(args, id)...)

	return t.findAfter(ctx, id, err)
}

func (t sqlTable) Delete(ctx context.Context, id int) (bool, error) {
	result, err := t.db.ExecContext(ctx, t.placeholders("DELETE FROM "+t.name+" WHERE id = ?"), id)

	if err != nil {
		return false, err
	}

	count, err := result.RowsAffected()

	return count > 0, err
}

func (t sqlTable) findAfter(ctx context.Context, id int, err error) (Row, error) {
	if err != nil {
		return nil, err
	}

	return t.Find(ctx, id)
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

func (t sqlTable) query(ctx context.Context, statement string, args ...any) ([]Row, error) {
	rows, err := t.db.QueryContext(ctx, t.placeholders(statement), args...)

	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	return scanRows(rows)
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

func scanRows(rows *sql.Rows) ([]Row, error) {
	columns, err := rows.Columns()
	result := []Row{}

	for err == nil && rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))

		for i := range values {
			pointers[i] = &values[i]
		}

		if err = rows.Scan(pointers...); err == nil {
			result = append(result, toRow(columns, values))
		}
	}

	if err != nil {
		return nil, err
	}

	return result, rows.Err()
}

// toRow keeps the values as JSON reads them: text for bytes, int for integers.
func toRow(columns []string, values []any) Row {
	row := Row{}

	for i, column := range columns {
		switch value := values[i].(type) {
		case []byte:
			row[column] = string(value)
		case int64:
			row[column] = int(value)
		default:
			row[column] = value
		}
	}

	return row
}

// conditions is the WHERE of the query: every field but sort must equal its value.
func conditions(query map[string]any) (string, []any, error) {
	columns, args, err := columnsOf(without(query, "sort"))

	if err != nil || len(columns) == 0 {
		return "", nil, err
	}

	return " WHERE " + strings.Join(columns, " = ? AND ") + " = ?", args, nil
}

func orderBy(sort any) (string, error) {
	name, _ := sort.(string)
	column, descending := strings.CutPrefix(name, "-")

	if column == "" {
		column = "id"
	}

	if !tableName.MatchString(column) {
		return "", fmt.Errorf("orbel: %q is not a valid column to sort by", column)
	}

	if descending {
		return " ORDER BY " + column + " DESC", nil
	}

	return " ORDER BY " + column, nil
}

// columnsOf returns the columns in name order with their values; a column name must be snake_case.
func columnsOf(values Row) ([]string, []any, error) {
	columns := slices.Sorted(maps.Keys(values))
	args := make([]any, len(columns))

	for i, column := range columns {
		if !tableName.MatchString(column) {
			return nil, nil, fmt.Errorf("orbel: %q is not a valid column name", column)
		}

		args[i] = values[column]
	}

	return columns, args, nil
}
