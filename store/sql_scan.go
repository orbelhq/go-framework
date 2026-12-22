package store

import (
	"database/sql"
	"errors"
	"reflect"
)

// scanRows reads every row; the rows read before an error are returned with it.
func scanRows(rows *sql.Rows) ([]record, error) {
	columns, err := rows.Columns()
	result := []record{}

	for err == nil && rows.Next() {
		var row record
		row, err = scanRow(rows, columns)
		result = append(result, row)
	}

	return result, errors.Join(err, rows.Err())
}

func scanRow(rows *sql.Rows, columns []string) (record, error) {
	values := make([]any, len(columns))
	pointers := make([]any, len(columns))

	for i := range values {
		pointers[i] = &values[i]
	}

	if err := rows.Scan(pointers...); err != nil {
		return nil, err
	}

	return toRow(columns, values), nil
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
