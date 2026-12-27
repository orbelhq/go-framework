package orbel_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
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

// ok answers {"ok": true}.
func ok(*orbel.Request, orbel.None) (any, error) {
	return orbel.JSON{"ok": true}, nil
}

// grouped is an API whose routes sit in groups, each with its middlewares.
var grouped = behind(serving(
	orbel.Get("/open", ok),
	orbel.Get("/public", ok).Use(trace("route")),
	orbel.Group("/admin").Use(trace("admin")).Routes(
		orbel.Get("/stats", ok).Use(trace("stats")),
		orbel.Group("/reports/{id:int}").Routes(
			orbel.Get("", func(_ *orbel.Request, in ShowParams) (ShowParams, error) { return in, nil }),
		),
	),
), trace("app"))

// traced fails the test unless the middlewares of the names wrapped the response, in their order.
func traced(t *testing.T, res *orbeltest.Response, names ...string) {
	t.Helper()

	if got := res.Header.Values("X-Trace"); !slices.Equal(got, names) {
		t.Errorf("X-Trace = %v, want %v", got, names)
	}
}

func TestAGroupPrefixesItsRoutes(t *testing.T) {
	client := orbeltest.New(t, grouped)

	want(t, client.Get("/v1/admin/stats"), status(http.StatusOK), body("data.ok", true))
	want(t, client.Get("/v1/admin/reports/7"), status(http.StatusOK), body("data.ID", 7))
	want(t, client.Get("/v1/stats"), status(http.StatusNotFound))
}

func TestTheMiddlewaresOfAGroupAndARouteWrapOnlyTheirRoutes(t *testing.T) {
	client := orbeltest.New(t, grouped)

	traced(t, client.Get("/v1/open"), "app")
	traced(t, client.Get("/v1/public"), "app", "route")
	traced(t, client.Get("/v1/admin/stats"), "app", "admin", "stats")
	traced(t, client.Get("/v1/admin/reports/1"), "app", "admin")
	traced(t, client.Get("/v1/missing"), "app")
}

func TestAGroupRequiresASessionOnEachOfItsRoutes(t *testing.T) {
	client := orbeltest.New(t, serving(
		orbel.Group("/admin").RequireSession().Routes(orbel.Get("/stats", ok)),
		orbel.Get("/open", ok),
	))

	want(t, client.Get("/v1/admin/stats"), status(http.StatusUnauthorized))
	want(t, client.Get("/v1/open"), status(http.StatusOK))
}

func TestTwoVersionsShareTheRoutesOfADomain(t *testing.T) {
	routes := orbel.Routes{orbel.Get("/stats", ok).Summary("Show the stats")}
	app := built(t, func(app *orbel.App) {
		app.Version(1, routes)
		app.Version(2, routes)
	})

	var got []string
	for route := range app.Endpoints() {
		got = append(got, fmt.Sprint(route.Version, " ", route.Method, " ", route.Path, " ", route.Summary))
	}

	if want := []string{"1 GET /v1/stats Show the stats", "2 GET /v2/stats Show the stats"}; !slices.Equal(got, want) {
		t.Errorf("Endpoints() = %q, want %q", got, want)
	}
}

func TestARouteDescribesItsHandlerAndItsInput(t *testing.T) {
	routes := slices.Collect(built(t, api).Endpoints())
	list, create := routes[0], routes[1]

	properties, _ := list.Input["properties"].(map[string]any)
	required, _ := create.Input["required"].([]string)

	if list.Handler != "v3_test.userHandler.list" || properties["sort"] == nil || !slices.Contains(required, "email") {
		t.Errorf("Endpoints() = %+v and %+v", list, create)
	}
}

func TestARouteWithoutAVersionAnswersAtItsOwnPath(t *testing.T) {
	client := orbeltest.New(t, func(app *orbel.App) {
		app.Routes(orbel.Routes{orbel.Get("/webhooks", ok)})
		app.Version(1, orbel.Routes{orbel.Get("/stats", ok)})
	})

	want(t, client.Get("/webhooks"), status(http.StatusOK))
	want(t, client.Get("/webhooks", "Accept-Version", "1"), status(http.StatusOK))
	want(t, client.Get("/stats", "Accept-Version", "1"), status(http.StatusOK))
	want(t, client.Get("/v1/webhooks"), status(http.StatusNotFound))
}

func TestAnIntegerOfThePathIsWrittenInOneWayOnly(t *testing.T) {
	client, _ := withAda(t)

	want(t, client.Get("/v1/users/99999999999999999999"), status(http.StatusNotFound),
		body("detail", `No route matches "/v1/users/99999999999999999999".`))
	want(t, client.Get("/v1/users/0001"), status(http.StatusNotFound))
	want(t, client.Get("/v1/users/-1"), status(http.StatusNotFound))
	want(t, client.Get("/v1/users/abc"), status(http.StatusNotFound))
}

func TestOnlyAPaginatedRouteReadsThePage(t *testing.T) {
	client, _ := withAda(t)

	want(t, client.Get("/v1/users/1?page=0"), status(http.StatusOK))
	want(t, client.Get("/v1/users?page=0"), status(http.StatusBadRequest))
}

func TestADeclarationOnceTheAPIIsBuiltPanics(t *testing.T) {
	app := built(t, api)

	for name, declare := range map[string]func(){
		"Use":       func() { app.Use(trace("late")) },
		"Version":   func() { app.Version(2) },
		"Deprecate": func() { app.Deprecate(1, day(2026, time.December, 20), time.Time{}) },
		"Throttle":  func() { app.Throttle(1, time.Minute) },
		"Seeds":     func() { app.Seeds() },
	} {
		t.Run(name, func(t *testing.T) { panics(t, declare) })
	}
}

// wrongRoutes are routes that New refuses, with a part of the reason.
var wrongRoutes = map[string]struct {
	routes []orbel.Endpoint
	reason string
}{
	"unclosed":  {[]orbel.Endpoint{orbel.Get("/users/{id", ok)}, "is not written as /users/{id:int}"},
	"unopened":  {[]orbel.Endpoint{orbel.Get("/users/id}", ok)}, "is not written as /users/{id:int}"},
	"unnamed":   {[]orbel.Endpoint{orbel.Get("/users/{}", ok)}, "is not written as /users/{id:int}"},
	"untyped":   {[]orbel.Endpoint{orbel.Get("/users/{id:float}", ok)}, "is not written as /users/{id:int}"},
	"trailing":  {[]orbel.Endpoint{orbel.Get("/users/", ok)}, "is not written as /users/{id:int}"},
	"repeated":  {[]orbel.Endpoint{orbel.Get("/users/{id}/friends/{id}", ok)}, "the path names {id} twice"},
	"twice":     {[]orbel.Endpoint{orbel.Get("/users", ok), orbel.Get("/users", ok)}, "it is declared twice"},
	"one place": {[]orbel.Endpoint{orbel.Get("/users/{id:int}", ok), orbel.Get("/users/{slug}", ok)}, "one place has one"},
	"one tool": {[]orbel.Endpoint{orbel.Get("/users/{id}", ok).MCP(), orbel.Get("/users/id", ok).MCP()},
		"the tool get_v1_users_id is already GET /v1/users/{id}"},
	"one argument": {[]orbel.Endpoint{orbel.Put("/labels/{name}", itsInput[Label]).MCP()},
		`a tool has one argument "name", which two parts of its input name`},
}

func TestARouteThatCannotBeCalledStopsTheStart(t *testing.T) {
	for name, wrong := range wrongRoutes {
		t.Run(name, func(t *testing.T) { holdsAll(t, refusal(t, serving(wrong.routes...)), wrong.reason) })
	}
}

func TestAWrongVersionStopsTheStart(t *testing.T) {
	since := day(2026, time.December, 20)

	for reason, declare := range map[string]func(app *orbel.App){
		"the version 0 is below 1":                       func(app *orbel.App) { app.Version(0) },
		"declared twice":                                 func(app *orbel.App) { app.Version(1); app.Version(1) },
		"has a deprecation link before it is deprecated": func(app *orbel.App) { app.DeprecationLink(1, "https://a.b") },
		`"docs" is no link: write it https://...`: func(app *orbel.App) {
			app.Version(1)
			app.Deprecate(1, since, time.Time{})
			app.DeprecationLink(1, "docs")
		},
		"the version 3 is not open: call app.Versions(3)": func(app *orbel.App) { app.Deprecate(3, since, time.Time{}) },
		"1 stops before it is deprecated": func(app *orbel.App) {
			app.Version(1)
			app.Deprecate(1, since,
				day(2026, 12, 19))
		},
	} {
		t.Run(reason, func(t *testing.T) { holdsAll(t, refusal(t, declare), reason) })
	}
}

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

func TestADeprecatedVersionAnnouncesItsSunset(t *testing.T) {
	client := orbeltest.New(t, func(app *orbel.App) {
		api(app)
		app.Version(2, orbel.Routes{orbel.Get("/ping", ok)})
		app.Deprecate(1, day(2026, time.December, 20), day(2027, time.July, 1))
	})

	want(t, client.Get("/v1/users"), status(http.StatusOK), header("Deprecation", "@1797724800"),
		header("Sunset", "Thu, 01 Jul 2027 00:00:00 GMT"))
	want(t, client.Get("/v1/users/99"), status(http.StatusNotFound), header("Deprecation", "@1797724800"))
	want(t, client.Get("/v2/ping"), status(http.StatusOK), header("Deprecation", ""), header("Sunset", ""))
}

func TestAVersionIsDeprecatedWithoutASunset(t *testing.T) {
	client := orbeltest.New(t, func(app *orbel.App) {
		api(app)
		app.Deprecate(1, day(2026, time.December, 20), time.Time{})
	})

	want(t, client.Get("/v1/users"), status(http.StatusOK), header("Deprecation", "@1797724800"), header("Sunset", ""))
}

func TestADeprecatedVersionLinksItsPage(t *testing.T) {
	for want, sunset := range map[string]time.Time{
		`<https://example.com/v2>; rel="deprecation"`:        {},
		`<https://example.com/v2>; rel="deprecation sunset"`: day(2027, time.July, 1),
	} {
		client := orbeltest.New(t, func(app *orbel.App) {
			api(app)
			app.Deprecate(1, day(2026, time.December, 20), sunset)
			app.DeprecationLink(1, "https://example.com/v2")
		})

		if link := client.Get("/v1/users").Header.Get("Link"); link != want {
			t.Errorf("Link = %s, want %s", link, want)
		}
	}
}

// derived is an API whose routes and groups start from the same ones, which have three middlewares: enough for an
// append to leave room that two copies would share.
func derived(app *orbel.App) {
	base := orbel.Get("/first", ok).Use(trace("a")).Use(trace("b")).Use(trace("c")).Header("X-Base", "Of both.")
	second := base.Use(trace("second")).Header("X-Second", "Of the second.")
	first := base.Use(trace("first")).Header("X-First", "Of the first.")
	second.Path = "/second"

	group := orbel.Group("/group").Use(trace("a")).Use(trace("b")).Use(trace("c"))
	guarded := group.Use(trace("guarded")).RequireSession().Routes(orbel.Get("/guarded", ok))
	open := group.Use(trace("open")).Routes(orbel.Get("/open", ok))

	app.Version(1, orbel.Routes{first, second, guarded, open})
}

func TestRoutesThatStartFromTheSameOneKeepTheirOwnMiddlewares(t *testing.T) {
	client := orbeltest.New(t, derived)

	traced(t, client.Get("/v1/first"), "a", "b", "c", "first")
	traced(t, client.Get("/v1/second"), "a", "b", "c", "second")
	traced(t, client.Get("/v1/group/open"), "a", "b", "c", "open")
	want(t, client.Get("/v1/group/open"), status(http.StatusOK))
	want(t, client.Get("/v1/group/guarded"), status(http.StatusUnauthorized))
}

func TestRoutesThatStartFromTheSameOneKeepTheirOwnHeaders(t *testing.T) {
	document := documentOf(t, built(t, derived))

	for header, times := range map[string]int{"X-Base": 2, "X-First": 1, "X-Second": 1} {
		if got := strings.Count(document, `"`+header+`"`); got != times {
			t.Errorf("the document names %s %d times, want %d", header, got, times)
		}
	}
}

func TestAMethodLeavesItsRouteAsItWas(t *testing.T) {
	base := orbel.Post("/stats", ok)
	_ = base.Summary("Lost").MCP().Idempotent().RequirePrecondition().MaxBody(1).RequireSession()

	client := orbeltest.New(t, serving(base))
	want(t, client.Post("/v1/stats", nil), status(http.StatusOK))
	want(t, client.Post("/mcp", nil), status(http.StatusNotFound))
}
