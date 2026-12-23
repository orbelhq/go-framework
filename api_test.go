package orbel_test

import (
	"context"
	"errors"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/domain"
	"github.com/orbelhq/go-framework/v3/problem"
	"github.com/orbelhq/go-framework/v3/store"
)

// User is a row of the table users, and what the API answers for it.
type User struct {
	ID    int    `json:"id"`
	Email string `json:"email" store:"unique"`
	Name  string `json:"name"`
}

// The inputs of the users.
type (
	ListParams struct {
		Name string `query:"name"`
		Sort string `query:"sort" validate:"oneof=id -id name -name"`
	}
	// UserFilter selects the users of a list by the fields of User.
	UserFilter struct {
		Name string `json:"name,omitempty"`
	}
	ShowParams struct {
		ID int `path:"id"`
	}
	CreateParams struct {
		Email string `json:"email" validate:"required,email"`
		Name  string `json:"name" validate:"required,max=80"`
	}
	UpdateParams struct {
		ID    int     `path:"id"`
		Email *string `json:"email,omitempty" validate:"email"`
		Name  *string `json:"name,omitempty" validate:"max=80"`
	}
)

// api is the API of the tests: the users, and routes that fail.
func api(app *orbel.App) {
	app.Version(1, userRoutes(app), failingRoutes())
}

// usersTable is the table of the users, created as a migration would.
func usersTable(app *orbel.App) *store.Table[User] {
	_, err := app.DB().ExecContext(context.Background(), "CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, "+
		"email TEXT NOT NULL UNIQUE, name TEXT NOT NULL)")
	if err != nil {
		panic(err)
	}

	return store.NewTable[User](app.Storage())
}

// userHandler answers the routes of the users.
type userHandler struct{ users *store.Table[User] }

// userRoutes are the routes of the users.
func userRoutes(app *orbel.App) orbel.Routes {
	users := userHandler{usersTable(app)}

	return orbel.Routes{
		orbel.Get("/users", users.list),
		orbel.Post("/users", users.create),
		orbel.Get("/users/{id:int}", users.show).Summary("Show a user"),
		orbel.Patch("/users/{id:int}", users.update).Precondition(),
		orbel.Delete("/users/{id:int}", users.delete).Precondition(),
	}
}

func (h userHandler) list(r *orbel.Request, in ListParams) (store.Page[User], error) {
	return h.users.Paginate(r.Context(), r.Page(), UserFilter{Name: in.Name}, store.SortBy(in.Sort))
}

func (h userHandler) create(r *orbel.Request, in CreateParams) (orbel.Created[User], error) {
	user, err := h.users.Create(r.Context(), in)

	return orbel.Created[User]{Body: user}, err
}

func (h userHandler) show(r *orbel.Request, in ShowParams) (User, error) {
	return h.users.Find(r.Context(), in.ID)
}

func (h userHandler) update(r *orbel.Request, in UpdateParams) (User, error) {
	return h.users.Update(r.Context(), in.ID, in, orbel.Precondition(r, itself))
}

func (h userHandler) delete(r *orbel.Request, in ShowParams) (orbel.None, error) {
	return orbel.None{}, h.users.Delete(r.Context(), in.ID, orbel.Precondition(r, itself))
}

// itself is the view of a user, which the API answers as it is stored.
func itself(user User) User { return user }

// failingRoutes are routes whose handler fails, each in its own way.
func failingRoutes() orbel.Routes {
	return orbel.Routes{
		orbel.Get("/conflict", failing(problem.New(409, "Taken."))),
		orbel.Get("/refused", failing(domain.Refused("The order is already paid."))),
		orbel.Get("/crash", failing(errors.New("database password leaked"))),
		orbel.Get("/panic", func(*orbel.Request, orbel.None) (any, error) { panic("index out of range") }),
	}
}

// failing is a handler that returns the error.
func failing(err error) orbel.HandlerFunc[orbel.None, any] {
	return func(*orbel.Request, orbel.None) (any, error) { return nil, err }
}

// answering is a handler that returns the value.
func answering[Out any](value Out) orbel.HandlerFunc[orbel.None, Out] {
	return func(*orbel.Request, orbel.None) (Out, error) { return value, nil }
}
