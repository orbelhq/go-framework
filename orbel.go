// Package orbel is a micro framework to design and serve JSON APIs in minutes: versioned routes, validation,
// resources and errors as RFC 9457 problem details.
package orbel

import (
	"cmp"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/orbelhq/go-framework/cache"
	"github.com/orbelhq/go-framework/config"
	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/database"
)

// Version is the version of Orbel.
const Version = "0.7.0"

// App is an Orbel API: its settings, its database, its storage, its cache, its logger and its routes.
type App struct {
	Name     string
	Env      config.Env
	Debug    bool
	DB       *sql.DB
	Dialect  string
	Storage  *data.Storage
	Cache    *cache.Cache
	Sessions *Sessions
	Log      *slog.Logger

	routes      []*Route
	middlewares []Middleware
	deprecated  map[int]deprecation
	seeds       []func(seed *data.Seeder)
	chain       http.Handler
}

// New reads the .env file of the working directory and returns the API. APP_DEBUG=true shows the message of
// internal errors, unless APP_ENV=production. DB_CONNECTION opens the database, and STORAGE_DRIVER=database keeps
// the tables of the repositories in it.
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
	app.useDatabase()
	lifetime := time.Duration(env.Int("SESSION_LIFETIME", 7200)) * time.Second
	app.Sessions = &Sessions{cache: app.Cache, lifetime: lifetime, cookies: env.Bool("SESSION_COOKIE")}
	app.chain = http.HandlerFunc(app.route)

	return app
}

// useDatabase opens DB_CONNECTION, if set, and stores the tables in it with STORAGE_DRIVER=database.
func (a *App) useDatabase() {
	if a.Env.Get("DB_CONNECTION", "") != "" {
		db, dialect, err := database.Open(a.Env)

		if err != nil {
			panic(err.Error())
		}

		a.DB, a.Dialect = db, dialect
	}

	if a.Env.Get("STORAGE_DRIVER", "json") != "database" {
		return
	}

	if a.DB == nil {
		panic("orbel: STORAGE_DRIVER=database needs DB_CONNECTION")
	}

	a.Storage = data.NewSQLStorage(a.DB, a.Dialect)
}

// Version declares the routes of version n, served under /v{n}: app.Version(1, routes.V1).
func (a *App) Version(n int, routes func(r *Router, app *App)) {
	routes(&Router{version: n, routes: &a.routes}, a)
}

// Seeds adds the seeds that orbel db:seed runs: app.Seeds(seeds.Run).
func (a *App) Seeds(seeds ...func(seed *data.Seeder)) {
	a.seeds = append(a.seeds, seeds...)
}

// Seed runs the seeds in the storage and returns the number of rows inserted in each table.
func (a *App) Seed() (map[string]int, error) {
	seeder := data.NewSeeder(a.Storage)

	for _, seed := range a.seeds {
		if seeder.Err() == nil {
			seed(seeder)
		}
	}

	return seeder.Counts(), seeder.Err()
}

// Routes lists the routes in the order they were declared.
func (a *App) Routes() []*Route {
	return a.routes
}

// Run serves the API on PORT, 8000 by default, until the process stops.
func (a *App) Run() {
	address := ":" + a.Env.Get("PORT", "8000")
	server := &http.Server{
		Addr: address, Handler: a, ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: time.Minute, WriteTimeout: time.Minute, IdleTimeout: 2 * time.Minute,
	}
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
