package store

import (
	"context"
	"maps"
	"slices"
	"strings"
)

// uniqueColumns are the columns that the unique rule checks, guarded by the lock of the storage, or of its transaction.
// A column is known from the first check of its rule in the process, which comes before the first write that the rule
// lets through: a write made before it is not refused. A seed checks the unique fields of its rows that hold a
// value, and so makes their columns known.
type uniqueColumns map[uniqueColumn]bool

// uniqueColumn is a column of a JSON file.
type uniqueColumn struct {
	file, column string
}

// Unique tells whether no other row than id holds the value in the column, and keeps the column unique from then on.
func (t jsonTable) Unique(ctx context.Context, column string, value any, id int) (bool, error) {
	defer t.hold(ctx)()

	rows, err := t.read(ctx)
	if err != nil {
		return false, err
	}

	t.unique[uniqueColumn{t.name, column}] = true

	return !anyRowHolds(rows, column, value, id), nil
}

// conflictOf is ErrConflict when another row than id holds a value of a unique column that the values write.
func (t jsonTable) conflictOf(rows map[int]record, values record, id int) error {
	taken := func(column string) bool {
		return t.unique[uniqueColumn{t.name, column}] && heldElsewhere(rows, column, values[column], id)
	}
	columns := slices.Sorted(maps.Keys(values))

	if i := slices.IndexFunc(columns, taken); i >= 0 {
		return held(strings.TrimSuffix(t.name, ".json"), columns[i], values[columns[i]])
	}

	return nil
}

// heldElsewhere tells whether a row other than id holds the value in the column. A missing value, nil or "", is held
// by none, as the unique rule skips it.
func heldElsewhere(rows map[int]record, column string, value any, id int) bool {
	return !isBlank(value) && anyRowHolds(rows, column, value, id)
}

// isBlank tells whether the value is nil or "".
func isBlank(value any) bool {
	return value == nil || value == ""
}

// anyRowHolds tells whether a row other than id holds the value in the column; a deleted row holds none.
func anyRowHolds(rows map[int]record, column string, value any, id int) bool {
	holds := false

	for rowID, row := range rows {
		holds = holds || holdsInstead(rowID, id, row[column], value)
	}

	return holds
}

// holdsInstead tells whether current, the value of the column in the row rowID, is the value, in a row other than id.
func holdsInstead(rowID, id int, current, value any) bool {
	return rowID != id && same(current, value)
}
