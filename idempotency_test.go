package orbel_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/database"
	"github.com/orbelhq/go-framework/v3/orbeltest"
	"github.com/orbelhq/go-framework/v3/store"
)

// createKeys is the migration that orbel make migration idempotency writes, without its index.
const createKeys = "CREATE TABLE idempotency_keys (id VARCHAR(64) PRIMARY KEY, fingerprint VARCHAR(64) NOT NULL, " +
	"owner VARCHAR(32) NOT NULL, response TEXT NOT NULL, expires_at BIGINT NOT NULL)"

// firstKey is the header of a key, as the draft writes it.
var firstKey = []string{"Idempotency-Key", `"8e03978e-40d5-43e8-bc93-6894a57f9324"`}

// replayed is the header of an answer that the key already got.
const replayed = "Idempotent-Replayed"

type note struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
}

type noteParams struct {
	Urgent bool   `query:"urgent"`
	Title  string `json:"title" validate:"max=20"`
}

// writeNote is a handler that writes a note, then ends as after says.
func writeNote(
	app *orbel.App, after func(r *orbel.Request) (int, error),
) orbel.HandlerFunc[noteParams, orbel.Response[orbel.Created[note]]] {
	table := store.NewTable[note](app.Storage())

	return func(r *orbel.Request, in noteParams) (orbel.Response[orbel.Created[note]], error) {
		written, err := table.Create(r.Context(), note{Title: in.Title})
		if err != nil {
			return orbel.Response[orbel.Created[note]]{}, err
		}

		status, err := after(r)

		return orbel.Response[orbel.Created[note]]{
			Status: status, Header: http.Header{"X-Why": {in.Title}}, Body: orbel.Created[note]{Body: written},
		}, err
	}
}

// answers ends a handler with the status.
func answers(status int, err error) func(r *orbel.Request) (int, error) {
	return func(*orbel.Request) (int, error) { return status, err }
}

// notes is an API whose routes are idempotent, with the number of its rows by table.
func notes(t *testing.T, ends func(r *orbel.Request) (int, error)) (*orbeltest.Client, func() [2]int) {
	t.Helper()

	client := orbeltest.New(t, func(app *orbel.App) {
		write := writeNote(app, ends)
		app.Routes(orbel.Routes{
			orbel.Post("/notes", write).Idempotent(), orbel.Patch("/notes", write).Idempotent(),
		})
	}, withTables(t, "CREATE TABLE notes (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT)", createKeys))

	return client, func() [2]int { return [2]int{count(t, client, "notes"), count(t, client, "idempotency_keys")} }
}

// withTables creates tables before the API starts, as orbel migrate does.
func withTables(t *testing.T, statements ...string) func(cfg *orbel.Config) {
	t.Helper()

	return func(cfg *orbel.Config) {
		db, err := database.OpenForMigrations(t.Context(), cfg.DatabaseURL)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := db.ExecContext(t.Context(), strings.Join(statements, ";")); err != nil {
			t.Fatal(err)
		}

		_ = db.Close()
	}
}

func execute(t *testing.T, client *orbeltest.Client, statements ...string) {
	t.Helper()

	for _, statement := range statements {
		if _, err := client.App().DB().ExecContext(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
}

func count(t *testing.T, client *orbeltest.Client, table string) int {
	t.Helper()

	rows := 0

	err := client.App().DB().QueryRowContext(t.Context(), "SELECT count(*) FROM "+table).Scan(&rows)
	if err != nil {
		t.Fatal(err)
	}

	return rows
}

func TestTheSameRequestGetsTheFirstAnswerAndWritesOnce(t *testing.T) {
	client, rows := notes(t, answers(0, nil))
	first := client.Post("/notes", orbel.JSON{"title": "a"}, firstKey...)

	for _, key := range []string{firstKey[1], "8e03978e-40d5-43e8-bc93-6894a57f9324"} {
		want(t, client.Post("/notes", orbel.JSON{"title": "a"}, "Idempotency-Key", key), status(first.Status),
			header(replayed, "true"), header("X-Why", "a"), header("Content-Type", "application/json"),
			body("data", jsonPath(t, first, "data")))
	}

	want(t, first, values(replayed))

	if got := rows(); got != [2]int{1, 1} || first.Status != http.StatusCreated {
		t.Errorf("first = %d, notes and keys = %v, want 201 and one of each", first.Status, got)
	}
}

func TestAnotherKeyClientOrMethodIsAnotherRequest(t *testing.T) {
	client, rows := notes(t, answers(0, nil))
	sent := orbel.JSON{"title": "a"}

	client.Post("/notes", sent, firstKey...)
	client.Post("/notes", sent, "Idempotency-Key", "other")
	client.Post("/notes", sent, append(firstKey, "Authorization", "Bearer other")...)
	client.Patch("/notes", sent, firstKey...)

	if got := rows(); got != [2]int{4, 4} {
		t.Errorf("notes and keys = %v, want 4 of each", got)
	}
}

func TestAKeyThatCameWithAnotherRequestIsRefused(t *testing.T) {
	client, rows := notes(t, answers(0, nil))
	client.Post("/notes", orbel.JSON{"title": "a"}, firstKey...)

	for path, title := range map[string]string{"/notes": "b", "/notes?urgent=true": "a"} {
		want(t, client.Post(path, orbel.JSON{"title": title}, firstKey...), status(http.StatusUnprocessableEntity),
			body("detail", "This Idempotency-Key came with another request: send a new one."))
	}

	if got := rows(); got != [2]int{1, 1} {
		t.Errorf("notes and keys = %v, want one of each", got)
	}
}

func TestARequestWithoutAValidKeyIsRefused(t *testing.T) {
	client, _ := notes(t, answers(0, nil))

	for _, headers := range [][]string{nil, {"Idempotency-Key", `"open`}, {"Idempotency-Key", "two keys"}} {
		want(t, client.Post("/notes", nil, headers...), status(http.StatusBadRequest),
			body("detail", "Send an Idempotency-Key, such as a new UUID, and the same one to try again."))
	}

	want(t, client.Post("/notes", "text", firstKey...), status(http.StatusBadRequest))
}

func TestTheSameRequestIsRefusedWhileTheFirstOneRuns(t *testing.T) {
	var client *orbeltest.Client

	client, rows := notes(t, func(*orbel.Request) (int, error) {
		refused := client.Post("/notes", nil, firstKey...)
		want(t, refused, status(http.StatusConflict),
			body("detail", "The first request with this Idempotency-Key still runs. Try again in a moment."))

		// What is left of the lease of a minute.
		if wait, err := strconv.Atoi(refused.Header.Get("Retry-After")); err != nil || wait < 50 || wait > 60 {
			t.Errorf("Retry-After = %d, %v, want about 60", wait, err)
		}

		return 0, nil
	})

	want(t, client.Post("/notes", nil, firstKey...), status(http.StatusCreated))

	if got := rows(); got != [2]int{1, 1} {
		t.Errorf("notes and keys = %v, want one of each", got)
	}
}

func TestAnErrorOfTheServerIsNeverKept(t *testing.T) {
	for name, end := range map[string]func(r *orbel.Request) (int, error){
		"an error": answers(0, errors.New("broken")), "a 503": answers(http.StatusServiceUnavailable, nil),
		"a panic": func(*orbel.Request) (int, error) { panic("broken") },
	} {
		client, rows := notes(t, end)
		first, again := client.Post("/notes", nil, firstKey...), client.Post("/notes", nil, firstKey...)

		if got := rows(); first.Status < 500 || again.Status != first.Status || got != [2]int{} {
			t.Errorf("after %s = %d, %d, notes and keys = %v, want the error twice and none", name, first.Status,
				again.Status, got)
		}
	}
}

func TestAClientThatLeavesGivesItsKeyBack(t *testing.T) {
	ctx, leave := context.WithCancel(t.Context())
	client, rows := notes(t, func(*orbel.Request) (int, error) {
		leave()

		return 0, nil
	})
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, "/notes", nil)
	client.Send(request, firstKey...)

	if got := rows(); got != [2]int{} {
		t.Errorf("notes and keys = %v, want none", got)
	}
}

func TestAKeyThatACrashLeftServesAgainAfterItsLease(t *testing.T) {
	client, rows := notes(t, answers(0, nil))
	client.Post("/notes", nil, firstKey...)
	execute(t, client, "UPDATE idempotency_keys SET response = '', owner = 'gone'")
	want(t, client.Post("/notes", nil, firstKey...), status(http.StatusConflict))
	execute(t, client, "UPDATE idempotency_keys SET expires_at = 1")
	want(t, client.Post("/notes", nil, firstKey...), status(http.StatusCreated))

	if got := rows(); got != [2]int{2, 1} {
		t.Errorf("notes and keys = %v, want 2 and 1", got)
	}
}

func TestThePruneDeletesTheExpiredKeysOnly(t *testing.T) {
	client, rows := notes(t, answers(0, nil))
	client.Post("/notes", nil, firstKey...)
	execute(t, client, "UPDATE idempotency_keys SET expires_at = 1")
	client.Post("/notes", nil, "Idempotency-Key", "new")

	if err := client.App().Prune(t.Context()); err != nil || rows() != [2]int{2, 1} {
		t.Errorf("Prune = %v, notes and keys = %v, want 2 and 1", err, rows())
	}
}

func TestTheDocumentSaysTheKeyAndItsProblems(t *testing.T) {
	client, _ := notes(t, answers(0, nil))
	document, err := json.Marshal(client.App().OpenAPI())

	if err != nil {
		t.Fatal(err)
	}

	holdsAll(t, string(document),
		`"in":"header","name":"Idempotency-Key","required":true`, `"400":{"$ref"`, `"409":{"$ref"`, `"422":{"$ref"`,
	)
}

func TestARouteWhoseKeyNoClientSendsStopsTheStart(t *testing.T) {
	for part, route := range map[string]*orbel.Route{
		"only a POST or a PATCH":               orbel.Put("/notes", noNote).Idempotent(),
		"an AI agent sends no Idempotency-Key": orbel.Post("/notes", noNote).Idempotent().MCP(),
	} {
		holdsAll(t, refusal(t, func(app *orbel.App) { app.Routes(orbel.Routes{route}) }), part)
	}
}

func TestAnIdempotentRouteWithoutItsTableStopsTheStart(t *testing.T) {
	got := refusal(t, func(app *orbel.App) { app.Routes(orbel.Routes{orbel.Post("/notes", noNote).Idempotent()}) })

	holdsAll(t, got, "orbel: POST /notes is Idempotent and needs the table idempotency_keys",
		"orbel make migration idempotency writes and orbel migrate creates", "no such table")
}

func noNote(*orbel.Request, orbel.None) (orbel.None, error) { return orbel.None{}, nil }
