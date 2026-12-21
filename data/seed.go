package data

import "context"

// Seeder fills tables with fake rows, for orbel db seed. Like a bufio.Scanner, it keeps the first error: read it
// with Err once the seeds ran.
type Seeder struct {
	storage *Storage
	fake    *Fake
	counts  map[string]int
	err     error
}

// NewSeeder returns the seeder of the storage, with fresh fake values.
func NewSeeder(storage *Storage) *Seeder {
	return &Seeder{storage: storage, fake: &Fake{}, counts: map[string]int{}}
}

// Table inserts count rows in the table, each made by row from the fake values and its number, from 1. A row is a
// struct read through its json tags, such as the CreateParams of the domain:
//
//	seed.Table(ctx, "users", 20, func(fake *data.Fake, n int) any {
//		return users.CreateParams{Name: fake.Name(), Email: fake.Email()}
//	})
func (s *Seeder) Table(ctx context.Context, name string, count int, row func(fake *Fake, n int) any) {
	table := s.storage.open(name)

	for n := 1; n <= count && s.err == nil; n++ {
		var values record

		if values, s.err = rowOf(row(s.fake, n)); s.err != nil {
			return
		}

		if _, s.err = table.Insert(ctx, values); s.err == nil {
			s.counts[name]++
		}
	}
}

// Counts gives the number of rows inserted in each table.
func (s *Seeder) Counts() map[string]int {
	return s.counts
}

// Err is the first error of an insert, or nil.
func (s *Seeder) Err() error {
	return s.err
}
