package users

import (
	"context"

	"github.com/orbelhq/go-framework/v2/store"
)

// Service opens the tables.
type Service struct {
	*store.Table[User]

	storage *store.Storage
	search  *Search
}

// NewService uses a file of queries.
func NewService(storage *store.Storage) *Service {
	return &Service{Table: store.NewTable[User](storage), storage: storage, search: NewSearch(storage)}
}

// Rows shows a table.
func (s *Service) Rows() *store.Table[User] { return s.Table }

// First is a use case.
func (s *Service) First(ctx context.Context) (User, error) { return s.search.first(ctx) }
