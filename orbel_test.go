package orbel_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
	"github.com/orbelhq/go-framework/v2/store"
)

func TestAUserIsCreatedListedChangedThenDeleted(t *testing.T) {
	client := orbeltest.New(t, api)
	ada := map[string]any{"id": 1, "email": "ada@example.com", "name": "Ada"}

	want(
		t,
		client.Post("/v1/users", CreateParams{Email: "ada@example.com", Name: "Ada"}),
		status(http.StatusCreated),
		header("Location", "/v1/users/1"),
		body("data", ada),
	)
	want(t, client.Get("/v1/users"), status(http.StatusOK), body("data", []any{ada}), body("meta.total", 1))
	want(t, client.Patch("/v1/users/1", orbel.JSON{"name": "Ada L."}), status(http.StatusOK), body("data.name", "Ada L."))
	want(t, client.Delete("/v1/users/1"), status(http.StatusNoContent))
	want(t, client.Get("/v1/users/1"), status(http.StatusNotFound), body("detail", "Nothing in users has the id 1."))
}

func TestADeletedUserIsGoneAndItsIDIsNeverGivenAgain(t *testing.T) {
	client, _ := withAda(t)

	want(t, client.Delete("/v1/users/1"), status(http.StatusNoContent))
	want(t, client.Delete("/v1/users/1"), status(http.StatusNotFound))
	want(t, client.Patch("/v1/users/1", orbel.JSON{"name": "Nobody"}), status(http.StatusNotFound))
	want(t, client.Get("/v1/users"), body("meta.total", 0))
	// A deleted id is never given again, as with an auto-increment key in SQL.
	want(t, client.Post("/v1/users", CreateParams{Email: "alan@example.com", Name: "Alan"}), body("data.id", 2))
}

func TestTheListFiltersSortsAndPaginates(t *testing.T) {
	client := withAdaAndAlan(t)

	want(t, client.Get("/v1/users?sort=-id"), body("data.0.name", "Alan"))
	want(t, client.Get("/v1/users?sort=name"), body("data.0.name", "Ada"))
	want(t, client.Get("/v1/users?name=Ada"), body("meta.total", 1))
	want(
		t,
		client.Get("/v1/users?page=2&per_page=1"),
		body("data.0.name", "Alan"),
		body("meta", map[string]any{"page": 2, "per_page": 1, "total": 2, "last_page": 2}),
	)
}

func TestTheListRefusesAWrongSortOrPage(t *testing.T) {
	client := withAdaAndAlan(t)

	want(t, client.Get("/v1/users?sort=email"), status(http.StatusUnprocessableEntity))
	want(t, client.Get("/v1/users?per_page=101"), status(400))
	want(t, client.Get("/v1/users?page=0"), status(400))
	want(t, client.Get("/v1/users?page=9223372036854775807"), status(400))
}

func TestRoutesAnswer404405OptionsAndHead(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/nothing"), status(http.StatusNotFound), body("detail", `No route matches "/v1/nothing".`))
	want(t, client.Get("/v1/users/abc"), status(http.StatusNotFound))
	want(t, client.Put("/v1/users/1", orbel.JSON{}), status(405), header("Allow", "GET, HEAD, PATCH, DELETE, OPTIONS"))
	want(
		t,
		client.Send(bare(t, "OPTIONS", "/v1/users")),
		status(http.StatusNoContent),
		header("Allow", "GET, HEAD, POST, OPTIONS"),
	)

	want(t, client.Send(bare(t, "HEAD", "/v1/users")), status(http.StatusOK), emptyBody)
}

func TestTheAcceptVersionHeaderSelectsTheVersion(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", CreateParams{Email: "ada@example.com", Name: "Ada"})

	want(t, client.Get("/users/1", "Accept-Version", "1"), status(http.StatusOK), body("data.name", "Ada"))
	want(t, client.Get("/users/1"), status(http.StatusNotFound))
}

func TestTheBodyMustBeAJSONObject(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Post("/v1/users", "text"), status(400), body("detail", "The request body must be a JSON object."))
	want(t, client.Send(bare(t, "POST", "/v1/users")), status(http.StatusUnprocessableEntity))
}

func TestAPageKeepsTheOrderOfItsMeta(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", CreateParams{Email: "ada@example.com", Name: "Ada"})

	got := string(client.Get("/v1/users").Body)

	if !strings.Contains(got, `"data":[{"id":1,"email":"ada@example.com","name":"Ada"}],`+
		`"meta":{"page":1,"per_page":20,"total":1,"last_page":1}`) {
		t.Errorf("body = %s", got)
	}
}

func TestHealthAnswersOk(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/health"), status(http.StatusOK), body("data.status", "ok"), header("Cache-Control", "no-store"))
}

func TestReadyAnswersWhileTheDatabaseDoes(t *testing.T) {
	client := orbeltest.New(t, api)
	want(t, client.Get("/ready"), status(http.StatusOK), body("data.status", "ok"), header("Cache-Control", "no-store"))

	if err := client.App().Close(); err != nil {
		t.Fatal(err)
	}

	want(t, client.Get("/ready"), status(http.StatusServiceUnavailable), body("detail", "The storage does not answer."))
	want(t, client.Get("/health"), status(http.StatusOK))
}

func TestNewClosesAndReportsEveryMistakeAtOnce(t *testing.T) {
	got := refusal(t, func(app *orbel.App) {
		app.Version(0)
		app.Version(1, orbel.Routes{orbel.Get("/users/{id", ok)})
	})

	holdsAll(t, got, "orbel: the version 0 is below 1 or declared twice", `GET /v1/users/{id: the path "/v1/users/{id"`)
}

func TestTheSeedsFillTheTablesInOneTransaction(t *testing.T) {
	app := built(t, func(app *orbel.App) {
		users := usersTable(app)
		app.Seeds(func(ctx context.Context, _ *store.Seeder) error {
			_, err := users.Create(ctx, CreateParams{Email: "ada@example.com", Name: "Ada"})

			return err
		}, func(context.Context, *store.Seeder) error { return errors.New("no more") })
	})
	_, err := app.Seed(t.Context())
	stored, countErr := store.NewTable[User](app.Storage()).Paginate(t.Context(), store.PageRequest{Number: 1, Size: 1},
		nil)

	if got := fmt.Sprint(err, countErr, stored.Total); got != "no more <nil> 0" {
		t.Errorf("Seed error, Paginate error, users = %s, want no user kept", got)
	}
}

func TestSeedCountsTheRows(t *testing.T) {
	app := built(t, func(app *orbel.App) {
		app.Seeds(func(context.Context, *store.Seeder) error { return nil })
	})

	if counts, err := app.Seed(t.Context()); err != nil || len(counts) != 0 {
		t.Errorf("Seed() = %v, %v, want no row", counts, err)
	}
}

func TestAnEntryPointOfTheFrameworkIsRead(t *testing.T) {
	client := orbeltest.New(t, api)

	for _, path := range []string{"/health", "/ready"} {
		want(t, client.Post(path, nil), status(http.StatusMethodNotAllowed), header("Allow", "GET, HEAD"))
		want(t, client.Send(bare(t, http.MethodOptions, path)), status(http.StatusNoContent), header("Allow", "GET, HEAD"))
	}
}

func TestAStructThatIsNoModelStopsTheStart(t *testing.T) {
	got := refusal(t, func(app *orbel.App) { store.NewTable[Label](app.Storage()) })

	holdsAll(t, got, `store: orbel_test.Label needs its id: ID int `+"`json:\"id\"`")
	panics(t, func() { refusal(t, func(*orbel.App) { panic("a bug") }) })
}
