package data

// DefaultSize is the number of items of a page when ?per_page is missing; MaxSize is the most a page holds.
const (
	DefaultSize = 20
	MaxSize     = 100
)

// Page is the page a list returns, read from ?page=2&per_page=20.
type Page struct {
	Number int
	Size   int
}

// Offset is the number of items before the page.
func (p Page) Offset() int {
	return (p.Number - 1) * p.Size
}

// Paginated is one page of a list and the total number of items.
type Paginated[T any] struct {
	Items []T
	Total int
	Page  Page
}

// Meta is rendered next to the items: {"page": 2, "per_page": 20, "total": 53, "last_page": 3}.
func (p Paginated[T]) Meta() map[string]int {
	last := max(1, (p.Total+p.Page.Size-1)/p.Page.Size)

	return map[string]int{"page": p.Page.Number, "per_page": p.Page.Size, "total": p.Total, "last_page": last}
}

// Data returns the items as any: the "data" of the response, beside its "meta".
func (p Paginated[T]) Data() any {
	return p.Items
}
