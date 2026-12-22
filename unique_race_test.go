package orbel_test

import (
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/orbelhq/go-framework/orbeltest"
)

// race sends the same create of a user from many clients at once, and counts the answers by status.
type race struct {
	client *orbeltest.Client
	lock   sync.Mutex
	counts map[int]int
}

// create sends the create of Ada and counts its status.
func (r *race) create() {
	status := r.client.Post("/v1/users", map[string]any{"email": "ada@example.com", "name": "Ada"}).Status

	r.lock.Lock()
	defer r.lock.Unlock()

	r.counts[status]++
}

func TestManyCreatesOfOneEmailAtOnceStoreOneUser(t *testing.T) {
	var wait sync.WaitGroup

	race := &race{client: orbeltest.New(t, api), counts: map[int]int{}}

	for range 50 {
		wait.Go(race.create)
	}

	wait.Wait()

	refused := race.counts[http.StatusUnprocessableEntity] + race.counts[http.StatusConflict]
	if got := []int{race.counts[http.StatusCreated], refused}; !slices.Equal(got, []int{1, 49}) {
		t.Errorf("answers by status = %v, want one 201 and 49 of 422 or 409", race.counts)
	}
}
