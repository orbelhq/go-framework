// Package seeds fills the tables.
package seeds

import (
	"context"

	"github.com/orbelhq/go-framework/v2/store"

	"shop/internal/users"
)

// Users adds users.
func Users(ctx context.Context, seeder *store.Seeder) error {
	_ = users.NewSearch(seeder.Storage()) // want: leads to the tables of users: call its service instead
	_, err := users.NewService(seeder.Storage()).First(ctx)

	return err
}
