package users

import (
	"context"

	"github.com/orbelhq/go-framework/v2/store"
)

// Search holds a table: it leads there, but Found does not.
type Search struct {
	rows *store.Table[User]
}

// Found is a value.
type Found struct {
	User User
}

// NewSearch opens the table.
func NewSearch(storage *store.Storage) *Search {
	return &Search{rows: store.NewTable[User](storage)}
}

func (s *Search) first(ctx context.Context) (User, error) { return s.rows.Find(ctx, 1) }

// Last is a use case of the service, in another file.
func (s *Service) Last(ctx context.Context) (User, error) { return s.Table.Find(ctx, 2) }

// Reload is a query that the model would hide.
func (u User) Reload(ctx context.Context, search *Search) (User, error) { return search.first(ctx) }
