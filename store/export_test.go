package store

import (
	"context"
	"errors"
)

// Row is a stored row, for the tests of the package.
type Row = record

// RowTable is a table of rows, for the tests of the package.
type RowTable struct {
	rowTable
}

// Table opens a table, for the tests of the package.
func (s *Storage) Table(name string) RowTable {
	return RowTable{s.open(name)}
}

// Paginate counts the rows of the query, then reads one page of them.
func (t RowTable) Paginate(ctx context.Context, page PageRequest, q query) (Page[record], error) {
	total, countErr := t.Count(ctx, q.where)
	rows, err := t.Select(ctx, q, window{limit: page.Size, offset: page.Offset()})

	return Page[record]{Entries: rows, Total: total, Request: page}, errors.Join(countErr, err)
}

// Query is the query of a page, for the tests of the package.
func Query(where Row, sort string) query {
	return query{where: where, sort: sort}
}
