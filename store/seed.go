package store

import (
	"context"
	"maps"
)

// Seeder fills tables with fake rows, for orbel db seed.
type Seeder struct {
	storage *Storage
	fake    *Fake
	counts  map[string]int
}

// NewSeeder returns the seeder of the storage, with fresh fake values.
func NewSeeder(storage *Storage) *Seeder {
	return &Seeder{storage: storage, fake: &Fake{}, counts: map[string]int{}}
}

// Table inserts count rows in the table, each made by row from the fake values and its number, from 1. A row is a
// struct read through its json tags, such as the CreateParams of the domain:
//
//	return seed.Table(ctx, "users", 20, func(fake *store.Fake, n int) any {
//		return users.CreateParams{Name: fake.Name(), Email: fake.Email()}
//	})
//
// The rows are made first, all of them in memory, then inserted in one transaction: all of them, or none when one
// cannot be inserted, and on JSON storage the file is written once.
func (s *Seeder) Table(ctx context.Context, name string, count int, row func(fake *Fake, n int) any) error {
	rows, err := s.rows(count, row)
	if err != nil {
		return err
	}

	if err := s.storage.Transaction(ctx, insertingAll(s.storage.open(name), rows)); err != nil {
		return err
	}

	s.count(name, len(rows))

	return nil
}

// count adds the rows inserted in the table to its count; a table without one has none.
func (s *Seeder) count(name string, inserted int) {
	if inserted > 0 {
		s.counts[name] += inserted
	}
}

// rows are the count rows that row makes, read through their json tags.
func (s *Seeder) rows(count int, row func(fake *Fake, n int) any) ([]record, error) {
	rows := make([]record, 0, max(count, 0))

	var err error

	for n := 1; n <= count && err == nil; n++ {
		var made record

		made, err = rowOf(row(s.fake, n))
		rows = append(rows, made)
	}

	return rows, err
}

// insertingAll is the work that inserts the rows in the table, until one fails.
func insertingAll(table rowTable, rows []record) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		var err error

		for i := 0; i < len(rows) && err == nil; i++ {
			_, err = table.Insert(ctx, rows[i])
		}

		return err
	}
}

// Counts gives the number of rows inserted in each table, as a copy.
func (s *Seeder) Counts() map[string]int {
	return maps.Clone(s.counts)
}
