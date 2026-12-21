package store

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// withID is the row with its id, nil for a deleted one.
func withID(id int, row record) record {
	if isDeleted(row) {
		return nil
	}

	copied := record{"id": id}
	maps.Copy(copied, row)

	return copied
}

func withoutID(values record) record {
	copied := record{}
	maps.Copy(copied, values)
	delete(copied, "id")

	return copied
}

// isDeleted tells whether the row is a deleted one, or one that does not exist.
func isDeleted(row record) bool {
	return row == nil
}

func matches(row, where record) bool {
	equal := true

	for field, value := range where {
		equal = equal && reflect.DeepEqual(jsonValue(row[field]), jsonValue(value))
	}

	return equal
}

// jsonValue is the value as it reads back from JSON, so that 3 equals 3.0.
func jsonValue(value any) any {
	if number, ok := value.(int); ok {
		return float64(number)
	}

	return value
}

// sortRows sorts by the field, "-field" for descending, then by id.
func sortRows(rows []record, sort string) {
	field, descending := strings.CutPrefix(sort, "-")
	sign := direction(descending)

	slices.SortStableFunc(rows, func(a, b record) int { return sign * compareRows(a, b, field) })
}

// compareRows orders two rows by the field, then by id.
func compareRows(a, b record, field string) int {
	return cmp.Or(compare(jsonValue(a[field]), jsonValue(b[field])), compare(jsonValue(a["id"]), jsonValue(b["id"])))
}

// direction is -1 for a descending sort, 1 otherwise.
func direction(descending bool) int {
	if descending {
		return -1
	}

	return 1
}

// compare orders numbers, then text, then the rest by their printed form; nil comes first.
func compare(a, b any) int {
	if a == nil || b == nil {
		return cmp.Compare(rank(a), rank(b))
	}

	return compareValues(a, b)
}

func compareValues(a, b any) int {
	x, xNumber := a.(float64)
	y, yNumber := b.(float64)

	if xNumber && yNumber {
		return cmp.Compare(x, y)
	}

	return cmp.Compare(fmt.Sprint(a), fmt.Sprint(b))
}

func rank(value any) int {
	if value == nil {
		return 0
	}

	return 1
}
