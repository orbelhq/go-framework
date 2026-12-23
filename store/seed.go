package store

import "maps"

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

// Storage is the storage that the seeds fill, for the services that create their rows.
func (s *Seeder) Storage() *Storage {
	return s.storage
}

// Add creates count rows of a table through the service of their domain, whose rules hold for them too. Each is made
// from the fake values and its number, from 1:
//
//	service := users.NewService(seeder.Storage())
//
//	return seeder.Add("users", 20, func(fake *store.Fake, n int) error {
//		_, err := service.Create(ctx, users.CreateParams{Name: fake.Name(), Email: fake.Email()})
//
//		return err
//	})
//
// The name of the table is that of its count. Add stops at the first row that is refused.
func (s *Seeder) Add(name string, count int, create func(fake *Fake, n int) error) error {
	for n := 1; n <= count; n++ {
		if err := create(s.fake, n); err != nil {
			return err
		}

		s.counts[name]++
	}

	return nil
}

// Counts gives the number of rows inserted in each table, as a copy.
func (s *Seeder) Counts() map[string]int {
	return maps.Clone(s.counts)
}
