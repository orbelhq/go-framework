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
// It stops at the first row it cannot insert.
func (s *Seeder) Table(ctx context.Context, name string, count int, row func(fake *Fake, n int) any) error {
	table := s.storage.open(name)

	for n := 1; n <= count; n++ {
		if err := insert(ctx, table, row(s.fake, n)); err != nil {
			return err
		}

		s.counts[name]++
	}

	return nil
}

// insert stores the values of a struct as a new row of the table.
func insert(ctx context.Context, table rowTable, values any) error {
	row, err := rowOf(values)
	if err != nil {
		return err
	}

	_, err = table.Insert(ctx, row)

	return err
}

// Counts gives the number of rows inserted in each table, as a copy.
func (s *Seeder) Counts() map[string]int {
	return maps.Clone(s.counts)
}
