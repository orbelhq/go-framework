package store

import "strconv"

// DefaultPageSize is the number of items of a page when ?per_page is missing; MaxPageSize is the most a page holds.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// A table keeps every id as an int, which needs 64 bits: on a 32-bit platform (386, arm...), this constant is negative
// and the build stops here.
const _ uint = strconv.IntSize - 64

// PageRequest is the page a list asks for, read from ?page=2&per_page=20.
type PageRequest struct {
	Number int
	Size   int
}

// Offset is the number of items before the page.
func (p PageRequest) Offset() int {
	return (p.Number - 1) * p.Size
}

// Page is one page of a list and the total number of items.
type Page[T any] struct {
	Entries []T
	Total   int
	Request PageRequest
}

// Meta is rendered next to the items of a page: {"page": 2, "per_page": 20, "total": 53, "last_page": 3}.
type Meta struct {
	Page     int `json:"page"`
	PerPage  int `json:"per_page"`
	Total    int `json:"total"`
	LastPage int `json:"last_page"`
}

// Meta returns the position of the page in the list. A page without a size, such as one built by hand, has no
// pages to count: its last page is 1.
func (p Page[T]) Meta() Meta {
	return Meta{Page: p.Request.Number, PerPage: p.Request.Size, Total: p.Total, LastPage: p.Request.lastPage(p.Total)}
}

// lastPage is the number of pages of a list of total items, at least 1.
func (p PageRequest) lastPage(total int) int {
	if p.Size < 1 {
		return 1
	}

	return max(1, (total-1)/p.Size+1)
}

// Contents returns the items as any: the "data" of the response, beside its "meta".
func (p Page[T]) Contents() any {
	return p.Entries
}

// MapPage turns a page of models into a page of responses: store.MapPage(users, NewResponse).
func MapPage[T, U any](page Page[T], convert func(T) U) Page[U] {
	entries := make([]U, len(page.Entries))

	for i, entry := range page.Entries {
		entries[i] = convert(entry)
	}

	return Page[U]{Entries: entries, Total: page.Total, Request: page.Request}
}
