package orbel_test

import (
	"net/http"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// trace is a middleware that adds its name to the X-Trace header of the response.
func trace(name string) orbel.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Add("X-Trace", name)
			next.ServeHTTP(w, r)
		})
	}
}

func ok(*orbel.Request, orbel.None) (any, error) {
	return orbel.JSON{"ok": true}, nil
}

func grouped(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Use(trace("app"))
	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Get(r, "/open", ok)
		r.Use(trace("router"))
		orbel.Get(r, "/public", ok).Use(trace("route"))
		r.Group("/admin/", func(admin *orbel.Router) {
			admin.Use(trace("admin"))
			orbel.Get(admin, "/stats", ok).MCP()
			admin.Group("reports", func(reports *orbel.Router) {
				orbel.Get(reports, "/{id}", func(r *orbel.Request, _ orbel.None) (any, error) {
					return orbel.JSON{"id": r.ID()}, nil
				})
			})
		})
		orbel.Get(r, "/after", ok)
	})

	return app, nil
}

func traced(t *testing.T, res *orbeltest.Response, names ...string) {
	t.Helper()

	got := res.Header.Values("X-Trace")

	if len(got) != len(names) {
		t.Fatalf("X-Trace = %v, want %v", got, names)
	}

	for i, name := range names {
		if got[i] != name {
			t.Errorf("X-Trace = %v, want %v", got, names)
		}
	}
}

func TestAGroupPrefixesItsRoutes(t *testing.T) {
	client := orbeltest.New(t, grouped)

	want(t, client.Get("/v1/admin/stats"), http.StatusOK, body("data.ok", true))
	want(t, client.Get("/v1/admin/reports/7"), http.StatusOK, body("data.id", 7.0))
	want(t, client.Get("/v1/stats"), http.StatusNotFound)
}

func TestMiddlewaresOfARouterAndARouteWrapOnlyTheirRoutes(t *testing.T) {
	client := orbeltest.New(t, grouped)

	traced(t, client.Get("/v1/open"), "app")
	traced(t, client.Get("/v1/public"), "app", "router", "route")
	traced(t, client.Get("/v1/admin/stats"), "app", "router", "admin")
	traced(t, client.Get("/v1/admin/reports/1"), "app", "router", "admin")
	traced(t, client.Get("/v1/after"), "app", "router")
	traced(t, client.Get("/v1/missing"), "app")
}

func TestAToolGoesThroughTheMiddlewaresOfItsRoute(t *testing.T) {
	refuse := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"title":"Forbidden","status":403,"detail":"Admins only."}`))
		})
	}
	client := orbeltest.New(t, func(cfg orbel.Config) (*orbel.App, error) {
		app, err := orbel.New(cfg)
		if err != nil {
			return nil, err
		}

		app.Version(1, func(r *orbel.Router, _ *orbel.App) {
			orbel.Get(r, "/stats", ok).MCP().Use(refuse)
		})

		return app, nil
	})
	call := orbel.JSON{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": orbel.JSON{"name": "get_v1_stats", "arguments": orbel.JSON{}}}

	want(t, client.Get("/v1/stats"), http.StatusForbidden)
	want(t, client.Post("/mcp", call), http.StatusOK, body("result.isError", true))
}

func TestEachThrottleCountsOnItsOwn(t *testing.T) {
	client := orbeltest.New(t, func(cfg orbel.Config) (*orbel.App, error) {
		app, err := orbel.New(cfg)
		if err != nil {
			return nil, err
		}

		app.Use(app.Throttle("api", 10, time.Minute))
		app.Version(1, func(r *orbel.Router, app *orbel.App) {
			orbel.Post(r, "/login", ok).Use(app.Throttle("login", 2, time.Minute))
			orbel.Get(r, "/home", ok)
		})

		return app, nil
	})

	want(t, client.Post("/v1/login", nil), http.StatusOK, header("RateLimit-Remaining", "1"))
	want(t, client.Post("/v1/login", nil), http.StatusOK, header("RateLimit-Remaining", "0"))
	want(t, client.Post("/v1/login", nil), http.StatusTooManyRequests)
	want(t, client.Get("/v1/home"), http.StatusOK, header("RateLimit-Remaining", "6"))
}

func TestAnIDTooLargeForAnIntMatchesNoRoute(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"})

	want(t, client.Get("/v1/users/99999999999999999999"), http.StatusNotFound,
		body("detail", `No route matches "/v1/users/99999999999999999999".`))
	want(t, client.Get("/v1/users/0001"), http.StatusOK, body("data.id", 1))
}

func TestOnlyAPaginatedRouteReadsThePage(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"})

	want(t, client.Get("/v1/users/1?page=0"), http.StatusOK)
	want(t, client.Get("/v1/users?page=0"), http.StatusBadRequest)
}

func TestARouteMiddlewareIsBuiltOnce(t *testing.T) {
	built := 0
	counted := func(next http.Handler) http.Handler {
		built++

		return next
	}
	client := orbeltest.New(t, func(cfg orbel.Config) (*orbel.App, error) {
		app, err := orbel.New(cfg)
		if err != nil {
			return nil, err
		}

		app.Version(1, func(r *orbel.Router, _ *orbel.App) {
			orbel.Get(r, "/home", func(*orbel.Request, orbel.None) (any, error) { return "home", nil }).Use(counted)
		})

		return app, nil
	})

	for range 3 {
		want(t, client.Get("/v1/home"), http.StatusOK)
	}

	if built != 1 {
		t.Errorf("the middleware was built %d times, want once", built)
	}
}
