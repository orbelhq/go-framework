package store

// DefaultPageSize is the number of items of a page when ?per_page is missing; MaxPageSize is the most a page holds.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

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

// Meta returns the position of the page in the list.
func (p Page[T]) Meta() Meta {
	last := max(1, (p.Total+p.Request.Size-1)/p.Request.Size)

	return Meta{Page: p.Request.Number, PerPage: p.Request.Size, Total: p.Total, LastPage: last}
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
