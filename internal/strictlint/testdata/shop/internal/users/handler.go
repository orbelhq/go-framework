package users

import (
	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/store"
	"modernc.org/sqlite"
)

// Handler answers the routes.
type Handler struct {
	service *Service
	driver  sqlite.Driver // want: gives the tables
	teller  *Teller
	panel   *Panel     // want: leads to the tables: only the service uses it
	app     *orbel.App // want: gives the tables
}

// List answers a page, whose type is of the tables, and holds none.
func (h *Handler) List(r *orbel.Request, in Found) (store.Page[User], error) {
	return store.Page[User]{}, nil
}

// Show takes each way around.
func (h *Handler) Show(r *orbel.Request, in User) (User, error) {
	_, _ = h.service.First(r.Context())
	_, _ = h.service.Last(r.Context())
	_, _ = h.teller.Tell(r.Context())
	_, _ = h.service.Find(r.Context(), limit)    // want: h.service.Find gives the tables
	_, _ = h.service.Rows().Find(r.Context(), 1) // want: gives the tables
	_ = h.service.storage                        // want: gives the tables
	_, _ = in.Reload(r.Context(), nil)           // want: leads to the tables
	_ = shared                                   // want: shared leads to the tables
	_ = Count(nil)                               // want: Count leads to the tables

	return in, nil
}
