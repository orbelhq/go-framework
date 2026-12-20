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

// Map turns each item into something else, usually a resource: data.Map(users, users.Resource).
func Map[T, U any](page Paginated[T], convert func(T) U) Paginated[U] {
	items := make([]U, len(page.Items))

	for i, item := range page.Items {
		items[i] = convert(item)
	}

	return Paginated[U]{Items: items, Total: page.Total, Page: page.Page}
}

// Values returns the items as any, for the response.
func (p Paginated[T]) Values() any {
	return p.Items
}
