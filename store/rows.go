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
		equal = equal && same(row[field], value)
	}

	return equal
}

// sortRows sorts by the field, "-field" for descending, then by id.
func sortRows(rows []record, sort string) {
	field, descending := strings.CutPrefix(sort, "-")
	sign := direction(descending)

	slices.SortStableFunc(rows, func(a, b record) int { return sign * compareRows(a, b, field) })
}

// compareRows orders two rows by the field, then by id.
func compareRows(a, b record, field string) int {
	return cmp.Or(compare(a[field], b[field]), compare(a["id"], b["id"]))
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

// compareValues orders two numbers, and the rest by their printed form.
func compareValues(a, b any) int {
	if order, ok := compareNumbers(a, b); ok {
		return order
	}

	return cmp.Compare(fmt.Sprint(a), fmt.Sprint(b))
}

// compareNumbers orders two integers exactly and two other numbers as float64; false when one is not a number.
func compareNumbers(a, b any) (int, bool) {
	x, xWhole := a.(int)
	y, yWhole := b.(int)

	if xWhole && yWhole {
		return cmp.Compare(x, y), true
	}

	p, q, ok := bothDecimal(a, b)

	return cmp.Compare(p, q), ok
}

// same tells whether two values are equal, an integer equal to the decimal of the same value: 3 and 3.0.
func same(a, b any) bool {
	if order, ok := compareNumbers(a, b); ok {
		return order == 0
	}

	return reflect.DeepEqual(a, b)
}

// bothDecimal is the two values as float64, when both are numbers.
func bothDecimal(a, b any) (float64, float64, bool) {
	x, xOK := decimalOf(a)
	y, yOK := decimalOf(b)

	return x, y, xOK && yOK
}

// decimalOf is the number as a float64.
func decimalOf(value any) (float64, bool) {
	if whole, ok := value.(int); ok {
		return float64(whole), true
	}

	decimal, ok := value.(float64)

	return decimal, ok
}

func rank(value any) int {
	if value == nil {
		return 0
	}

	return 1
}
