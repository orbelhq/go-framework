// Package orbel is a micro framework to design and serve JSON APIs in minutes: versioned routes, validation,
// resources and errors as RFC 9457 problem details.
package orbel

import (
	"cmp"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/orbelhq/go-framework/cache"
	"github.com/orbelhq/go-framework/config"
	"github.com/orbelhq/go-framework/data"
)

// Version is the version of Orbel.
const Version = "0.3.0"

// App is an Orbel API: its settings, its storage, its cache, its logger and its routes.
type App struct {
	Name     string
	Env      config.Env
	Debug    bool
	Storage  *data.Storage
	Cache    *cache.Cache
	Sessions *Sessions
	Log      *slog.Logger

	routes      []*Route
	middlewares []Middleware
	deprecated  map[int]deprecation
	chain       http.Handler
}

// New reads the .env file of the working directory and returns the API. APP_DEBUG=true shows the message of
// internal errors, unless APP_ENV=production.
func New() *App {
	env, err := config.Load(".env")

	if err != nil {
		panic("orbel: cannot read .env: " + err.Error())
	}

	app := &App{
		Name:    env.Get("APP_NAME", "Orbel API"),
		Env:     env,
		Debug:   env.Bool("APP_DEBUG") && env.Get("APP_ENV", "production") != "production",
		Storage: data.NewStorage(env.Get("STORAGE_PATH", "storage/data")),
		Cache:   cache.New(env.Get("CACHE_PATH", "storage/cache")),
		Log:     newLogger(env.Get("LOG_LEVEL", "info")),
	}
	app.Sessions = &Sessions{cache: app.Cache, lifetime: time.Duration(env.Int("SESSION_LIFETIME", 7200)) * time.Second}
	app.chain = http.HandlerFunc(app.route)

	return app
}

// Version declares the routes of version n, served under /v{n}: app.Version(1, routes.V1).
func (a *App) Version(n int, routes func(r *Router, app *App)) {
	routes(&Router{version: n, routes: &a.routes}, a)
}

// Routes lists the routes in the order they were declared.
func (a *App) Routes() []*Route {
	return a.routes
}

// Run serves the API on PORT, 8000 by default, until the process stops.
func (a *App) Run() {
	address := ":" + a.Env.Get("PORT", "8000")
	server := &http.Server{Addr: address, Handler: a, ReadHeaderTimeout: 10 * time.Second}
	a.Log.Info("Serving " + a.Name + " on http://localhost" + address)

	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		a.Log.Error(err.Error())
		os.Exit(1)
	}
}

func newLogger(level string) *slog.Logger {
	var lowest slog.Level

	if err := lowest.UnmarshalText([]byte(cmp.Or(strings.ToLower(level), "info"))); err != nil {
		panic("orbel: unknown LOG_LEVEL " + level + ": use debug, info, warn or error")
	}

	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lowest}))
}
