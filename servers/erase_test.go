package servers_test

import (
	"testing"

	"github.com/orbelhq/go-framework/v2/database"
)

func TestAnErasedDatabaseIsMigratedAgain(t *testing.T) {
	db := server(t)
	dir := migrations(t, map[string]string{
		"0001_create_products.sql": createProducts[db.Dialect.Name()],
		"0002_create_reviews.sql":  createReviews[db.Dialect.Name()],
	})

	for range 2 {
		if err := database.Erase(t.Context(), db); err != nil {
			t.Fatal(err)
		}

		if applied, err := database.Migrate(t.Context(), db, dir); err != nil || len(applied) != 2 {
			t.Fatalf("applied %v, %v, want both files again", applied, err)
		}
	}
}
