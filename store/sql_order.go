package store

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/orbelhq/go-framework/internal/noun"
)

// orderBy is the ORDER BY clause of the sort, a column name with "-" before it for the descending order.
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
