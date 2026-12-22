package orbel_test

import (
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/orbelhq/go-framework/orbeltest"
)

// renames sends at once renames of Ada that all carry the ETag that she had, by every path to her, and counts
// the answers by status.
type renames struct {
	client *orbeltest.Client
	tag    string
	lock   sync.Mutex
	counts map[int]int
}

// paths are three ways to ask for user 1.
var paths = [][]string{{"/v1/users/1"}, {"/v1/users/01"}, {"/users/1", "Accept-Version", "1"}}

// rename sends the rename of number n and counts its status.
func (r *renames) rename(n int) {
	path := paths[n%len(paths)]
	headers := append([]string{"If-Match", r.tag}, path[1:]...)
	status := r.client.Patch(path[0], UpdateParams{Name: new(fmt.Sprint("Ada ", n))}, headers...).Status

	r.lock.Lock()
	defer r.lock.Unlock()

	r.counts[status]++
}

// race sends ten renames at once and checks that the ETag let one of them through.
func (r *renames) race(t *testing.T) {
	t.Helper()

	var wait sync.WaitGroup

	for n := range 10 {
		wait.Go(func() { r.rename(n) })
	}

	wait.Wait()

	if got := []int{r.counts[http.StatusOK], r.counts[http.StatusPreconditionFailed]}; !slices.Equal(got, []int{1, 9}) {
		t.Errorf("answers by status = %v, want one 200 and nine 412", r.counts)
	}
}

func TestManyWritesWithOneETagAtOnceChangeTheResourceOnce(t *testing.T) {
	for range 20 {
		client, tag := withAda(t)
		(&renames{client: client, tag: tag, counts: map[int]int{}}).race(t)
	}
}

func TestManyWritesWithOneETagAtOnceChangeASQLRowOnce(t *testing.T) {
	for range 5 {
		client := sqlUsers(t)
		tag := client.Get("/v1/users/1").Header.Get("ETag")
		(&renames{client: client, tag: tag, counts: map[int]int{}}).race(t)
	}
}
