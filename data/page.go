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

// Meta is rendered next to the items of a page: {"page": 2, "per_page": 20, "total": 53, "last_page": 3}.
type Meta struct {
	Page     int `json:"page"`
	PerPage  int `json:"per_page"`
	Total    int `json:"total"`
	LastPage int `json:"last_page"`
}

// Meta returns the position of the page in the list.
func (p Paginated[T]) Meta() Meta {
	last := max(1, (p.Total+p.Page.Size-1)/p.Page.Size)

	return Meta{Page: p.Page.Number, PerPage: p.Page.Size, Total: p.Total, LastPage: last}
}

// Data returns the items as any: the "data" of the response, beside its "meta".
func (p Paginated[T]) Data() any {
	return p.Items
}

// MapPage turns a page of models into a page of responses: data.MapPage(users, NewResponse).
func MapPage[T, U any](page Paginated[T], convert func(T) U) Paginated[U] {
	items := make([]U, len(page.Items))

	for i, item := range page.Items {
		items[i] = convert(item)
	}

	return Paginated[U]{Items: items, Total: page.Total, Page: page.Page}
}
