package orbel_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/orbeltest"
	"github.com/orbelhq/go-framework/problem"
)

type User struct {
	ID    int    `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

func resource(user User) orbel.JSON {
	return orbel.JSON{"id": user.ID, "email": user.Email, "name": user.Name}
}

func api() (*orbel.App, error) {
	app, err := orbel.New()

	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, app *orbel.App) {
		users := data.NewRepository[User](app.Storage)

		r.Get("/users", func(r *orbel.Request) (any, error) {
			page, err := users.Paginate(r.Context(), r.Page(), r.Input())

			return orbel.Collection(page, resource), err
		}).Rules(orbel.Rules{"name": "string", "sort": "in:id,-id,name,-name"})
		r.Get("/users/{id}", func(r *orbel.Request) (any, error) {
			user, err := users.Get(r.Context(), r.ID())

			return resource(user), err
		}).Summary("Show a user")
		r.Post("/users", func(r *orbel.Request) (any, error) {
			user, err := users.Create(r.Context(), r.Input())

			return resource(user), err
		}).Rules(orbel.Rules{"email": "required|email|unique:users", "name": "required|string|max:80"})
		r.Patch("/users/{id}", func(r *orbel.Request) (any, error) {
			user, err := users.Update(r.Context(), r.ID(), r.Input())

			return resource(user), err
		}).Rules(orbel.Rules{"email": "email|unique:users", "name": "string|max:80"})
		r.Delete("/users/{id}", func(r *orbel.Request) (any, error) {
			return nil, users.Delete(r.Context(), r.ID())
		})
		r.Get("/conflict", func(*orbel.Request) (any, error) { return nil, problem.New(409, "Taken.") })
		r.Get("/crash", func(*orbel.Request) (any, error) { return nil, errors.New("database password leaked") })
		r.Get("/panic", func(*orbel.Request) (any, error) { panic("index out of range") })
	})

	return app, nil
}

func TestAUserIsCreatedListedChangedThenDeleted(t *testing.T) {
	client := orbeltest.New(t, api)
	ada := map[string]any{"id": 1, "email": "ada@example.com", "name": "Ada"}

	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"}).
		AssertCreated().
		AssertHeader("Location", "/v1/users/1").
		AssertJSONPath("data", ada)
	client.Get("/v1/users").AssertOK().AssertJSONPath("data", []any{ada}).AssertJSONPath("meta.total", 1)
	client.Patch("/v1/users/1", orbel.JSON{"name": "Ada L."}).AssertOK().AssertJSONPath("data.name", "Ada L.")
	client.Delete("/v1/users/1").AssertNoContent()
	client.Get("/v1/users/1").AssertNotFound().AssertJSONPath("detail", "User 1 does not exist.")
	client.Delete("/v1/users/1").AssertNotFound()
	client.Patch("/v1/users/1", orbel.JSON{"name": "Nobody"}).AssertNotFound()
	client.Get("/v1/users").AssertJSONPath("meta.total", 0)
	// A deleted id is never given again, as with an auto-increment key in SQL.
	client.Post("/v1/users", orbel.JSON{"email": "alan@example.com", "name": "Alan"}).AssertJSONPath("data.id", 2)
}

func TestTheListFiltersSortsAndPaginates(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"})
	client.Post("/v1/users", orbel.JSON{"email": "alan@example.com", "name": "Alan"})

	client.Get("/v1/users?sort=-id").AssertJSONPath("data.0.name", "Alan")
	client.Get("/v1/users?sort=name").AssertJSONPath("data.0.name", "Ada")
	client.Get("/v1/users?name=Ada").AssertJSONPath("meta.total", 1)
	client.Get("/v1/users?page=2&per_page=1").
		AssertJSONPath("data.0.name", "Alan").
		AssertJSONPath("meta", map[string]any{"page": 2, "per_page": 1, "total": 2, "last_page": 2})
	client.Get("/v1/users?sort=email").AssertUnprocessable()
	client.Get("/v1/users?per_page=101").AssertStatus(400)
	client.Get("/v1/users?page=0").AssertStatus(400)
	client.Get("/v1/users?page=9223372036854775807").AssertStatus(400)
}

func TestAnInvalidUserIsRejectedWith422(t *testing.T) {
	client := orbeltest.New(t, api)

	client.Post("/v1/users", orbel.JSON{"email": "not-an-email"}).
		AssertUnprocessable().
		AssertHeader("Content-Type", "application/problem+json").
		AssertJSONPath("detail", "The request is invalid.").
		AssertJSONPath("errors", map[string]any{
			"email": []string{"The email field must be a valid email address."},
			"name":  []string{"The name field is required."},
		})
}

func TestAnEmailIsUsedOnlyOnce(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"}).AssertCreated()

	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Other"}).
		AssertUnprocessable().
		AssertJSONPath("errors.email", []string{"The email field is already taken."})
	client.Patch("/v1/users/1", orbel.JSON{"email": "ada@example.com"}).AssertOK()
}

func TestRoutesAnswer404405OptionsAndHead(t *testing.T) {
	client := orbeltest.New(t, api)

	client.Get("/v1/nothing").AssertNotFound().AssertJSONPath("detail", `No route matches "/v1/nothing".`)
	client.Get("/v1/users/abc").AssertNotFound()
	client.Put("/v1/users/1", orbel.JSON{}).
		AssertStatus(405).
		AssertHeader("Allow", "GET, HEAD, PATCH, DELETE, OPTIONS")
	client.Request("OPTIONS", "/v1/users", nil).AssertNoContent().AssertHeader("Allow", "GET, HEAD, POST, OPTIONS")

	head := client.Request("HEAD", "/v1/users", nil).AssertOK()

	if head.Recorder.Body.Len() != 0 {
		t.Errorf("HEAD returned a body: %s", head.Recorder.Body.String())
	}
}

func TestTheAcceptVersionHeaderSelectsTheVersion(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"})

	client.Get("/users/1", "Accept-Version", "1").AssertOK().AssertJSONPath("data.name", "Ada")
	client.Get("/users/1").AssertNotFound()
}

func TestTheBodyMustBeAJSONObject(t *testing.T) {
	client := orbeltest.New(t, api)

	client.Post("/v1/users", "text").AssertStatus(400).AssertJSONPath("detail", "The request body must be a JSON object.")
	client.Request("POST", "/v1/users", nil).AssertUnprocessable()
}

func TestErrorsAreProblemDetails(t *testing.T) {
	client := orbeltest.New(t, api)

	client.Get("/v1/conflict").AssertStatus(409).AssertJSONPath("title", "Conflict").AssertJSONPath("detail", "Taken.")
	client.Get("/v1/crash").AssertStatus(500).AssertJSONPath("detail", nil)
	client.Get("/v1/panic").AssertStatus(500).AssertJSONPath("detail", nil).AssertHeader("X-Content-Type-Options", "nosniff")
}

func TestDebugShowsTheMessageOfAnInternalError(t *testing.T) {
	t.Setenv("APP_DEBUG", "true")
	t.Setenv("APP_ENV", "local")
	client := orbeltest.New(t, api)

	client.Get("/v1/crash").AssertStatus(500).AssertJSONPath("detail", "database password leaked")
	client.Get("/v1/panic").AssertStatus(500).AssertJSONPath("title", "Internal Server Error")
}

func TestAnAbortedHandlerStillAbortsTheConnection(t *testing.T) {
	app := built(t, orbel.New)
	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		r.Get("/abort", func(*orbel.Request) (any, error) { panic(http.ErrAbortHandler) })
	})

	defer func() {
		if got := recover(); got != http.ErrAbortHandler {
			t.Errorf("recover() = %v, want http.ErrAbortHandler", got)
		}
	}()

	app.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/v1/abort", nil))
}

func TestHealthAnswersOk(t *testing.T) {
	client := orbeltest.New(t, api)

	client.Get("/health").AssertOK().AssertJSONPath("data.status", "ok").AssertHeader("Cache-Control", "no-store")
}

func TestTheRequestGivesItsParametersAndInput(t *testing.T) {
	app := func() (*orbel.App, error) {
		app, err := orbel.New()

		if err != nil {
			return nil, err
		}

		app.Version(2, func(r *orbel.Router, _ *orbel.App) {
			r.Put("/posts/{post_id}/tags/{slug}", func(r *orbel.Request) (any, error) {
				in := r.Input()

				return orbel.JSON{
					"post": r.Int("post_id"), "slug": r.PathValue("slug"),
					"name": in.String("name"), "rank": in.Int("rank"), "pinned": in.Bool("pinned"),
				}, nil
			}).Rules(orbel.Rules{"name": "string", "rank": "integer", "pinned": "boolean"})
		})

		return app, nil
	}
	client := orbeltest.New(t, app)

	client.Put("/v2/posts/3/tags/go", orbel.JSON{"name": "Go", "rank": 2, "pinned": true}).
		AssertOK().
		AssertJSONPath("data", map[string]any{"post": 3, "slug": "go", "name": "Go", "rank": 2, "pinned": true})
	client.Get("/v2/posts/x/tags/go").AssertNotFound()
}

func TestRowsWithoutTheSortedFieldComeFirst(t *testing.T) {
	storage := data.NewStorage(t.TempDir())
	table := storage.Table("users")
	_, _ = table.Insert(t.Context(), data.Row{"name": "Zoe"})
	_, _ = table.Insert(t.Context(), data.Row{})
	page, _ := table.Paginate(t.Context(), data.Page{Number: 1, Size: 10}, map[string]any{"sort": "name"})

	if len(page.Items) != 2 || page.Items[0]["name"] != nil {
		t.Errorf("items = %v", page.Items)
	}
}

func TestAProblemIsAnError(t *testing.T) {
	if got := problem.New(409, "Taken.").Error(); got != "409 Conflict: Taken." {
		t.Errorf("Error() = %q", got)
	}
}

// built is the API of a builder, for a test, which stops on an error.
func built(tb testing.TB, build func() (*orbel.App, error)) *orbel.App {
	tb.Helper()

	app, err := build()

	if err != nil {
		tb.Fatal(err)
	}

	return app
}
