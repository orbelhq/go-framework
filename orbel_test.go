package orbel_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
	"github.com/orbelhq/go-framework/problem"
	"github.com/orbelhq/go-framework/store"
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

// UserFilter selects the users of a list by the fields of User.
type UserFilter struct {
	Name string `json:"name,omitempty"`
}

type CreateParams struct {
	Email string `json:"email" validate:"required,email,unique=users"`
	Name  string `json:"name" validate:"required,max=80"`
}

type UpdateParams struct {
	Email *string `json:"email,omitempty" validate:"email,unique=users"`
	Name  *string `json:"name,omitempty" validate:"max=80"`
}

func api(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, app *orbel.App) {
		userRoutes(r, store.NewTable[User](app.Storage()))
		failingRoutes(r)
	})

	return app, nil
}

// userRoutes are the routes of the users, stored in a JSON table.
func userRoutes(r *orbel.Router, users *store.Table[User]) {
	orbel.Get(r, "/users", func(r *orbel.Request, params ListParams) (store.Page[UserResponse], error) {
		page, err := users.Paginate(r.Context(), r.Page(), UserFilter{Name: params.Name}, store.SortBy(params.Sort))

		return store.MapPage(page, newResponse), err
	})
	orbel.Get(r, "/users/{id}", func(r *orbel.Request, _ orbel.None) (UserResponse, error) {
		user, err := users.Find(r.Context(), r.ID())

		return newResponse(user), err
	}).Summary("Show a user")
	orbel.Post(r, "/users", func(r *orbel.Request, params CreateParams) (*orbel.Response, error) {
		user, err := users.Create(r.Context(), params)
		if err != nil {
			return nil, err
		}

		return orbel.Created(r.Location(user.ID), newResponse(user)), nil
	})
	userWrites(r, users)
}

// userWrites are the routes that change or delete a user, unless If-Match names another version of it.
func userWrites(r *orbel.Router, users *store.Table[User]) {
	orbel.Patch(r, "/users/{id}", func(r *orbel.Request, params UpdateParams) (UserResponse, error) {
		if err := unchanged(r, users); err != nil {
			return UserResponse{}, err
		}

		user, err := users.Update(r.Context(), r.ID(), params)

		return newResponse(user), err
	})
	orbel.Delete(r, "/users/{id}", func(r *orbel.Request, _ orbel.None) (orbel.None, error) {
		if err := unchanged(r, users); err != nil {
			return orbel.None{}, err
		}

		return orbel.None{}, users.Delete(r.Context(), r.ID())
	})
}

// unchanged reads the user of the request and checks its If-Match and If-None-Match against it.
func unchanged(r *orbel.Request, users *store.Table[User]) error {
	user, err := users.Find(r.Context(), r.ID())
	if err != nil {
		return err
	}

	return r.CheckPrecondition(newResponse(user))
}

// failingRoutes are routes whose handler fails, each in its own way.
func failingRoutes(r *orbel.Router) {
	orbel.Get(r, "/conflict", func(*orbel.Request, orbel.None) (any, error) { return nil, problem.New(409, "Taken.") })
	orbel.Get(r, "/taken", func(*orbel.Request, orbel.None) (any, error) {
		return nil, fmt.Errorf("insert: %w", store.ErrConflict)
	})
	orbel.Get(r, "/crash", func(*orbel.Request, orbel.None) (any, error) {
		return nil, errors.New("database password leaked")
	})
	orbel.Get(r, "/panic", func(*orbel.Request, orbel.None) (any, error) { panic("index out of range") })
}

func TestAUserIsCreatedListedChangedThenDeleted(t *testing.T) {
	client := orbeltest.New(t, api)
	ada := map[string]any{"id": 1, "email": "ada@example.com", "name": "Ada"}

	want(
		t,
		client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"}),
		http.StatusCreated,
		header("Location", "/v1/users/1"),
		body("data", ada),
	)
	want(t, client.Get("/v1/users"), http.StatusOK, body("data", []any{ada}), body("meta.total", 1))
	want(t, client.Patch("/v1/users/1", orbel.JSON{"name": "Ada L."}), http.StatusOK, body("data.name", "Ada L."))
	want(t, client.Delete("/v1/users/1"), http.StatusNoContent)
	want(t, client.Get("/v1/users/1"), http.StatusNotFound, body("detail", "User 1 does not exist."))
}

func TestADeletedUserIsGoneAndItsIDIsNeverGivenAgain(t *testing.T) {
	client, _ := withAda(t)

	want(t, client.Delete("/v1/users/1"), http.StatusNoContent)
	want(t, client.Delete("/v1/users/1"), http.StatusNotFound)
	want(t, client.Patch("/v1/users/1", orbel.JSON{"name": "Nobody"}), http.StatusNotFound)
	want(t, client.Get("/v1/users"), 0, body("meta.total", 0))
	// A deleted id is never given again, as with an auto-increment key in SQL.
	want(t, client.Post("/v1/users", orbel.JSON{"email": "alan@example.com", "name": "Alan"}), 0, body("data.id", 2))
}

func TestTheListFiltersSortsAndPaginates(t *testing.T) {
	client := withAdaAndAlan(t)

	want(t, client.Get("/v1/users?sort=-id"), 0, body("data.0.name", "Alan"))
	want(t, client.Get("/v1/users?sort=name"), 0, body("data.0.name", "Ada"))
	want(t, client.Get("/v1/users?name=Ada"), 0, body("meta.total", 1))
	want(
		t,
		client.Get("/v1/users?page=2&per_page=1"),
		0,
		body("data.0.name", "Alan"),
		body("meta", map[string]any{"page": 2, "per_page": 1, "total": 2, "last_page": 2}),
	)
}

func TestTheListRefusesAWrongSortOrPage(t *testing.T) {
	client := withAdaAndAlan(t)

	want(t, client.Get("/v1/users?sort=email"), http.StatusUnprocessableEntity)
	want(t, client.Get("/v1/users?per_page=101"), 400)
	want(t, client.Get("/v1/users?page=0"), 400)
	want(t, client.Get("/v1/users?page=9223372036854775807"), 400)
}

func TestRoutesAnswer404405OptionsAndHead(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/nothing"), http.StatusNotFound, body("detail", `No route matches "/v1/nothing".`))
	want(t, client.Get("/v1/users/abc"), http.StatusNotFound)
	want(t, client.Put("/v1/users/1", orbel.JSON{}), 405, header("Allow", "GET, HEAD, PATCH, DELETE, OPTIONS"))
	want(
		t,
		client.Request("OPTIONS", "/v1/users", nil),
		http.StatusNoContent,
		header("Allow", "GET, HEAD, POST, OPTIONS"),
	)

	want(t, client.Request("HEAD", "/v1/users", nil), http.StatusOK, emptyBody)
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

func TestAPageKeepsTheOrderOfItsMeta(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"})

	got := string(client.Get("/v1/users").Body)

	if !strings.Contains(got, `"data":[{"id":1,"email":"ada@example.com","name":"Ada"}],`+
		`"meta":{"page":1,"per_page":20,"total":1,"last_page":1}`) {
		t.Errorf("body = %s", got)
	}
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

// taggedPosts is an API whose version 2 tags a post with PUT /v2/posts/{post_id}/tags/{slug}.
func taggedPosts(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(2, func(r *orbel.Router, _ *orbel.App) {
		orbel.Put(r, "/posts/{post_id}/tags/{slug}", func(r *orbel.Request, in Tag) (any, error) {
			return orbel.JSON{
				"post": r.Int("post_id"), "slug": r.PathValue("slug"),
				"name": in.Name, "rank": in.Rank, "pinned": in.Pinned,
			}, nil
		})
	})

	return app, nil
}

func TestTheRequestGivesItsParametersAndInput(t *testing.T) {
	client := orbeltest.New(t, taggedPosts)

	want(
		t,
		client.Put("/v2/posts/3/tags/go", orbel.JSON{"name": "Go", "rank": 2, "pinned": true}),
		http.StatusOK,
		body("data", map[string]any{"post": 3, "slug": "go", "name": "Go", "rank": 2, "pinned": true}),
	)
	want(t, client.Get("/v2/posts/x/tags/go"), http.StatusNotFound)
}

// configured builds the API with the configuration that change modifies first.
func configured(
	build func(cfg orbel.Config) (*orbel.App, error), change func(cfg *orbel.Config),
) func(cfg orbel.Config) (*orbel.App, error) {
	return func(cfg orbel.Config) (*orbel.App, error) {
		change(&cfg)

		return build(cfg)
	}
}

// built is the API of a builder, for a test, which stops on an error.
func built(tb testing.TB, build func(cfg orbel.Config) (*orbel.App, error)) *orbel.App {
	tb.Helper()

	app, err := build(orbeltest.Config(tb))
	if err != nil {
		tb.Fatal(err)
	}

	return app
}
