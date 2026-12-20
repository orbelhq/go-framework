package orbel_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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

type UserResponse struct {
	ID    int    `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

func newResponse(user User) UserResponse {
	return UserResponse(user)
}

type ListParams struct {
	Name string `json:"name,omitempty"`
	Sort string `json:"sort,omitempty" validate:"oneof=id -id name -name"`
}

type CreateParams struct {
	Email string `json:"email" validate:"required,email,unique=users"`
	Name  string `json:"name" validate:"required,max=80"`
}

type UpdateParams struct {
	Email *string `json:"email,omitempty" validate:"email,unique=users"`
	Name  *string `json:"name,omitempty" validate:"max=80"`
}

func api() (*orbel.App, error) {
	app, err := orbel.New()

	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, app *orbel.App) {
		users := data.NewStore[User](app.Storage)

		r.Get("/users", func(r *orbel.Request) (any, error) {
			page, err := users.Paginate(r.Context(), r.Page(), orbel.Input[ListParams](r))

			return data.MapPage(page, newResponse), err
		}).Input(ListParams{})
		r.Get("/users/{id}", func(r *orbel.Request) (any, error) {
			user, err := users.Get(r.Context(), r.ID())

			return newResponse(user), err
		}).Summary("Show a user")
		r.Post("/users", func(r *orbel.Request) (any, error) {
			user, err := users.Create(r.Context(), orbel.Input[CreateParams](r))

			return newResponse(user), err
		}).Input(CreateParams{})
		r.Patch("/users/{id}", func(r *orbel.Request) (any, error) {
			user, err := users.Update(r.Context(), r.ID(), orbel.Input[UpdateParams](r))

			return newResponse(user), err
		}).Input(UpdateParams{})
		r.Delete("/users/{id}", func(r *orbel.Request) (any, error) {
			return nil, users.Delete(r.Context(), r.ID())
		})
		r.Get("/conflict", func(*orbel.Request) (any, error) { return nil, problem.New(409, "Taken.") })
		r.Get("/taken", func(*orbel.Request) (any, error) { return nil, fmt.Errorf("insert: %w", data.ErrConflict) })
		r.Get("/crash", func(*orbel.Request) (any, error) { return nil, errors.New("database password leaked") })
		r.Get("/panic", func(*orbel.Request) (any, error) { panic("index out of range") })
		r.Get("/wrong-input", func(r *orbel.Request) (any, error) { return orbel.Input[CreateParams](r), nil })
	})

	return app, nil
}

func TestAUserIsCreatedListedChangedThenDeleted(t *testing.T) {
	client := orbeltest.New(t, api)
	ada := map[string]any{"id": 1, "email": "ada@example.com", "name": "Ada"}

	want(t, client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"}), http.StatusCreated, header("Location", "/v1/users/1"), body("data", ada))
	want(t, client.Get("/v1/users"), http.StatusOK, body("data", []any{ada}), body("meta.total", 1))
	want(t, client.Patch("/v1/users/1", orbel.JSON{"name": "Ada L."}), http.StatusOK, body("data.name", "Ada L."))
	want(t, client.Delete("/v1/users/1"), http.StatusNoContent)
	want(t, client.Get("/v1/users/1"), http.StatusNotFound, body("detail", "User 1 does not exist."))
	want(t, client.Delete("/v1/users/1"), http.StatusNotFound)
	want(t, client.Patch("/v1/users/1", orbel.JSON{"name": "Nobody"}), http.StatusNotFound)
	want(t, client.Get("/v1/users"), 0, body("meta.total", 0))
	// A deleted id is never given again, as with an auto-increment key in SQL.
	want(t, client.Post("/v1/users", orbel.JSON{"email": "alan@example.com", "name": "Alan"}), 0, body("data.id", 2))
}

func TestTheListFiltersSortsAndPaginates(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"})
	client.Post("/v1/users", orbel.JSON{"email": "alan@example.com", "name": "Alan"})

	want(t, client.Get("/v1/users?sort=-id"), 0, body("data.0.name", "Alan"))
	want(t, client.Get("/v1/users?sort=name"), 0, body("data.0.name", "Ada"))
	want(t, client.Get("/v1/users?name=Ada"), 0, body("meta.total", 1))
	want(t, client.Get("/v1/users?page=2&per_page=1"), 0, body("data.0.name", "Alan"), body("meta", map[string]any{"page": 2, "per_page": 1, "total": 2, "last_page": 2}))
	want(t, client.Get("/v1/users?sort=email"), http.StatusUnprocessableEntity)
	want(t, client.Get("/v1/users?per_page=101"), 400)
	want(t, client.Get("/v1/users?page=0"), 400)
	want(t, client.Get("/v1/users?page=9223372036854775807"), 400)
}

func TestAnInvalidUserIsRejectedWith422(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Post("/v1/users", orbel.JSON{"email": "not-an-email"}), http.StatusUnprocessableEntity, header("Content-Type", "application/problem+json"), body("detail", "The request is invalid."), body("errors", map[string]any{
		"email": []string{"The email field must be a valid email address."},
		"name":  []string{"The name field is required."},
	}))
}

func TestAnEmailIsUsedOnlyOnce(t *testing.T) {
	client := orbeltest.New(t, api)
	want(t, client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"}), http.StatusCreated)

	want(t, client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Other"}), http.StatusUnprocessableEntity, body("errors.email", []string{"The email field is already taken."}))
	want(t, client.Patch("/v1/users/1", orbel.JSON{"email": "ada@example.com"}), http.StatusOK)
}

func TestRoutesAnswer404405OptionsAndHead(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/nothing"), http.StatusNotFound, body("detail", `No route matches "/v1/nothing".`))
	want(t, client.Get("/v1/users/abc"), http.StatusNotFound)
	want(t, client.Put("/v1/users/1", orbel.JSON{}), 405, header("Allow", "GET, HEAD, PATCH, DELETE, OPTIONS"))
	want(t, client.Request("OPTIONS", "/v1/users", nil), http.StatusNoContent, header("Allow", "GET, HEAD, POST, OPTIONS"))

	head := client.Request("HEAD", "/v1/users", nil)
	want(t, head, http.StatusOK)

	if len(head.Body) != 0 {
		t.Errorf("HEAD returned a body: %s", head.Body)
	}
}

func TestTheAcceptVersionHeaderSelectsTheVersion(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"})

	want(t, client.Get("/users/1", "Accept-Version", "1"), http.StatusOK, body("data.name", "Ada"))
	want(t, client.Get("/users/1"), http.StatusNotFound)
}

func TestTheBodyMustBeAJSONObject(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Post("/v1/users", "text"), 400, body("detail", "The request body must be a JSON object."))
	want(t, client.Request("POST", "/v1/users", nil), http.StatusUnprocessableEntity)
}

func TestErrorsAreProblemDetails(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/conflict"), 409, body("title", "Conflict"), body("detail", "Taken."))
	want(t, client.Get("/v1/crash"), 500, body("detail", nil))
	want(t, client.Get("/v1/panic"), 500, body("detail", nil), header("X-Content-Type-Options", "nosniff"))
}

func TestAPageKeepsTheOrderOfItsMeta(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"})

	got := string(client.Get("/v1/users").Body)

	if !strings.Contains(got, `"data":[{"id":1,"email":"ada@example.com","name":"Ada"}],`+
		`"meta":{"page":1,"per_page":20,"total":1,"last_page":1}`) {
		t.Errorf("body = %s", got)
	}
}

func TestReadingAnInputTheRouteDoesNotDeclareIsAnError(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/wrong-input"), http.StatusInternalServerError)
}

func TestDebugShowsTheMessageOfAnInternalError(t *testing.T) {
	t.Setenv("APP_DEBUG", "true")
	t.Setenv("APP_ENV", "local")
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/crash"), 500, body("detail", "database password leaked"))
	want(t, client.Get("/v1/panic"), 500, body("title", "Internal Server Error"))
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

	want(t, client.Get("/health"), http.StatusOK, body("data.status", "ok"), header("Cache-Control", "no-store"))
}

// Tag is the body of PUT /v2/posts/{post_id}/tags/{slug}.
type Tag struct {
	Name   string `json:"name"`
	Rank   int    `json:"rank"`
	Pinned bool   `json:"pinned"`
}

func TestTheRequestGivesItsParametersAndInput(t *testing.T) {
	app := func() (*orbel.App, error) {
		app, err := orbel.New()

		if err != nil {
			return nil, err
		}

		app.Version(2, func(r *orbel.Router, _ *orbel.App) {
			r.Put("/posts/{post_id}/tags/{slug}", func(r *orbel.Request) (any, error) {
				in := orbel.Input[Tag](r)

				return orbel.JSON{
					"post": r.Int("post_id"), "slug": r.PathValue("slug"),
					"name": in.Name, "rank": in.Rank, "pinned": in.Pinned,
				}, nil
			}).Input(Tag{})
		})

		return app, nil
	}
	client := orbeltest.New(t, app)

	want(t, client.Put("/v2/posts/3/tags/go", orbel.JSON{"name": "Go", "rank": 2, "pinned": true}), http.StatusOK, body("data", map[string]any{"post": 3, "slug": "go", "name": "Go", "rank": 2, "pinned": true}))
	want(t, client.Get("/v2/posts/x/tags/go"), http.StatusNotFound)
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

// Measure is the input of /v1/measures: a number of the query and a list of the body.
type Measure struct {
	Weight float64  `json:"weight"`
	Tags   []string `json:"tags"`
}

func TestAValueThatDoesNotFitItsFieldAnswers422(t *testing.T) {
	app := func() (*orbel.App, error) {
		app, err := orbel.New()

		if err != nil {
			return nil, err
		}

		app.Version(1, func(r *orbel.Router, _ *orbel.App) {
			measure := func(r *orbel.Request) (any, error) { return orbel.Input[Measure](r), nil }

			r.Get("/measures", measure).Input(Measure{})
			r.Post("/measures", measure).Input(Measure{})
		})

		return app, nil
	}
	client := orbeltest.New(t, app)

	want(t, client.Get("/v1/measures?weight=Inf"), http.StatusUnprocessableEntity,
		body("errors.weight", []any{"The weight field must be a number."}))
	want(t, client.Get("/v1/measures?weight=-Inf"), http.StatusUnprocessableEntity)
	want(t, client.Post("/v1/measures", orbel.JSON{"tags": []any{"a", 1}}), http.StatusUnprocessableEntity,
		body("errors.tags", []any{"The tags field holds a value of the wrong type."}))
	want(t, client.Post("/v1/measures", orbel.JSON{"weight": 2.5, "tags": []any{"a"}}), http.StatusCreated,
		body("data.weight", 2.5))
}

func TestAWriteThatAConstraintRefusesAnswers409(t *testing.T) {
	want(t, orbeltest.New(t, api).Get("/v1/taken"), http.StatusConflict,
		body("detail", "The data conflicts with a stored row, such as a value that must be unique."))
}
