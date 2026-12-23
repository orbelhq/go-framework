package servers_test

import (
	"net/http"
	"slices"
	"testing"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/console"
	"github.com/orbelhq/go-framework/v2/orbeltest"
	"github.com/orbelhq/go-framework/v2/store"
)

// Note is a model that only one request can write: a second write would answer 422.
type Note struct {
	ID string `json:"id"`
}

// writeOnce is an API whose route writes the note a.
func writeOnce(app *orbel.App) {
	notes := store.NewKeyedTable[Note, string](app.Storage())

	app.Routes(orbel.Routes{orbel.Post("/notes", func(r *orbel.Request, _ orbel.None) (orbel.Created[Note], error) {
		note, err := notes.Create(r.Context(), Note{ID: "a"})

		return orbel.Created[Note]{Body: note}, err
	}).Idempotent()})
}

// withKeys is the API in a project whose table of the keys the console wrote.
func withKeys(t *testing.T) *orbeltest.Client {
	t.Helper()
	inProject(t, "CREATE TABLE notes (id CHAR(1) PRIMARY KEY);")

	if code := console.Run(writeOnce, []string{"make", "migration", "idempotency"}); code != 0 {
		t.Fatalf("make migration idempotency = %d, want 0", code)
	}

	return orbeltest.New(t, writeOnce)
}

func TestRequestsWithOneKeyWriteOnce(t *testing.T) {
	api := withKeys(t)
	send := func() int { return api.Post("/notes", nil, "Idempotency-Key", "k").Status }

	expected := []int{http.StatusCreated, http.StatusConflict}
	if got := statusesAtOnce(send); slices.ContainsFunc(got, func(s int) bool { return !slices.Contains(expected, s) }) {
		t.Errorf("at once = %v, want 201 or 409", got)
	}

	if status := send(); status != http.StatusCreated {
		t.Errorf("again = %d, want the first answer, 201", status)
	}

	if err := api.App().Prune(t.Context()); err != nil {
		t.Error(err)
	}
}

// statusesAtOnce sends eight requests at once and gives their statuses.
func statusesAtOnce(send func() int) []int {
	statuses := make(chan int, 8)

	_ = atOnce(func() error {
		statuses <- send()

		return nil
	})
	close(statuses)

	var got []int
	for status := range statuses {
		got = append(got, status)
	}

	return got
}
