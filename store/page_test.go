package store_test

import (
	"math"
	"testing"

	"github.com/orbelhq/go-framework/v2/store"
)

// listOfPages is a list of a total of items, read in pages, and the last page it has.
type listOfPages struct {
	name    string
	request store.PageRequest
	total   int
	last    int
}

func TestTheMetaOfAPageCountsItsLastPage(t *testing.T) {
	for _, list := range []listOfPages{
		{"part of a page", store.PageRequest{Number: 1, Size: 20}, 41, 3},
		{"empty list", store.PageRequest{Number: 1, Size: 20}, 0, 1},
		{"page built by hand", store.PageRequest{}, 3, 1},
		{"largest total", store.PageRequest{Number: 1, Size: 20}, math.MaxInt, math.MaxInt/20 + 1},
	} {
		t.Run(list.name, list.endsOnItsLastPage)
	}
}

// endsOnItsLastPage fails the test unless the meta of a page of the list gives its last page.
func (list listOfPages) endsOnItsLastPage(t *testing.T) {
	if last := (store.Page[int]{Total: list.total, Request: list.request}).Meta().LastPage; last != list.last {
		t.Errorf("last page = %d, want %d", last, list.last)
	}
}

func TestAPagePastTheEndIsEmptyWithoutReadingARow(t *testing.T) {
	table, storage := users(t, "Ada", "Grace")
	// Without this column, the rows are counted, and not read.
	if _, err := storage.Connection(t.Context()).ExecContext(t.Context(),
		"ALTER TABLE users DROP COLUMN seen_at"); err != nil {
		t.Fatal(err)
	}

	_, readErr := table.Paginate(t.Context(), store.PageRequest{Number: 1, Size: 2}, nil)
	past, err := table.Paginate(t.Context(), store.PageRequest{Number: 2, Size: 2}, nil)

	expect(t, "true [] false 2 <nil>", readErr != nil, past.Entries, past.Entries == nil, past.Total, err)
}
