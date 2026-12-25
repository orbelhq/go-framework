package users

import "context"

// Facade names no table, and leads to one.
type Facade struct {
	search *Search
}

// Panel is a third step.
type Panel struct{ facade Facade }

// Count hides the panel behind any.
func Count(panel any) any {
	return panel.(Panel).facade.search
}

var shared = Facade{}

const limit = 10

// Teller stops at the service.
type Teller struct {
	service *Service
}

// Tell tells the first user.
func (t *Teller) Tell(ctx context.Context) (User, error) { return t.service.First(ctx) }
