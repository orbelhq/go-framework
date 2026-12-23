package servers_test

import (
	"net/http"
	"slices"
	"testing"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
	"github.com/orbelhq/go-framework/v2/store"
)

// createKeys is the migration that Route.Idempotent documents.
const createKeys = `CREATE TABLE idempotency_keys (
	id VARCHAR(64) PRIMARY KEY, fingerprint VARCHAR(64) NOT NULL, owner VARCHAR(32) NOT NULL, response TEXT NOT NULL,
	expires_at BIGINT NOT NULL
);
CREATE INDEX idempotency_keys_expires_at ON idempotency_keys (expires_at);
CREATE TABLE notes (id CHAR(1) PRIMARY KEY);
`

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

func TestRequestsWithOneKeyWriteOnce(t *testing.T) {
	inProject(t, createKeys)

	api := orbeltest.New(t, writeOnce)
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
