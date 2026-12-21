// Package orbel is a micro framework to design and serve JSON APIs in minutes: versioned routes, validation,
// typed inputs and responses, and errors as RFC 9457 problem details.
package orbel

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/orbelhq/go-framework/cache"
	"github.com/orbelhq/go-framework/config"
	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/database"
)

// Version is the version of Orbel.
const Version = "0.11.1"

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
	// RateCounter counts the requests of Throttle; nil counts them in the memory of the process.
	RateCounter RateCounter

	routes      []*Route
	middlewares []Middleware
	deprecated  map[int]deprecation
	seeds       []func(ctx context.Context, seed *data.Seeder) error
	chain       http.Handler
	proxies     []netip.Prefix
	throttles   int
}

// New reads the .env file of the working directory and returns the API. APP_DEBUG=true shows the message of
// internal errors, unless APP_ENV=production. DATABASE_URL opens the database, and STORAGE_DRIVER=database keeps
// the tables of the stores in it. It returns an error for a setting that is wrong.
func New() (*App, error) {
	env, err := config.Load(".env")
	if err != nil {
		return nil, fmt.Errorf("orbel: cannot read .env: %w", err)
	}

	set, err := readSettings(env)
	if err != nil {
		return nil, err
	}

	app := &App{
		Name:    env.Get("APP_NAME", "Orbel API"),
		Env:     env,
		Debug:   set.debug && env.Get("APP_ENV", "production") != "production",
		Storage: data.NewStorage(env.Get("STORAGE_PATH", "storage/data")),
		Cache:   cache.New(env.Get("CACHE_PATH", "storage/cache")),
		Log:     set.logger,
		proxies: set.proxies,
	}
	app.Sessions = &Sessions{cache: app.Cache, lifetime: set.lifetime, cookies: set.cookies}
	app.chain = http.HandlerFunc(app.route)

	if err := app.useDatabase(); err != nil {
		return nil, err
	}

	return app, nil
}

// settings are the values of .env that New checks.
type settings struct {
	debug    bool
	cookies  bool
	logger   *slog.Logger
	lifetime time.Duration
	proxies  []netip.Prefix
}

// readSettings reads APP_DEBUG, LOG_LEVEL, TRUSTED_PROXIES, SESSION_COOKIE and SESSION_LIFETIME, and returns the
// error of the first one that is wrong.
func readSettings(env config.Env) (settings, error) {
	debug, err := env.Bool("APP_DEBUG", false)
	if err != nil {
		return settings{}, err
	}

	logger, err := newLogger(env.Get("LOG_LEVEL", "info"))
	if err != nil {
		return settings{}, err
	}

	proxies, err := trustedProxies(env.Get("TRUSTED_PROXIES", ""))
	if err != nil {
		return settings{}, err
	}

	cookies, lifetime, err := readSessionSettings(env)
	if err != nil {
		return settings{}, err
	}

	return settings{debug: debug, cookies: cookies, logger: logger, lifetime: lifetime, proxies: proxies}, nil
}

// readSessionSettings reads SESSION_COOKIE and SESSION_LIFETIME.
func readSessionSettings(env config.Env) (bool, time.Duration, error) {
	cookies, err := env.Bool("SESSION_COOKIE", false)
	if err != nil {
		return false, 0, err
	}

	lifetime, err := env.Int("SESSION_LIFETIME", 7200)
	if err != nil {
		return false, 0, err
	}

	// A lifetime of 0 or less would keep the sessions in the cache forever.
	if lifetime < 1 {
		return false, 0, fmt.Errorf("orbel: SESSION_LIFETIME must be 1 second or more, not %d", lifetime)
	}

	return cookies, time.Duration(lifetime) * time.Second, nil
}

// useDatabase opens DATABASE_URL, if set, and stores the tables in it with STORAGE_DRIVER=database.
func (a *App) useDatabase() error {
	if databaseURL := a.Env.Get("DATABASE_URL", ""); databaseURL != "" {
		db, dialect, err := database.Open(databaseURL)
		if err != nil {
			return err
		}

		a.DB, a.Dialect = db, dialect
	}

	if a.Env.Get("STORAGE_DRIVER", "json") != "database" {
		return nil
	}

	if a.DB == nil {
		return errors.New("orbel: STORAGE_DRIVER=database needs DATABASE_URL")
	}

	a.Storage = data.NewSQLStorage(a.DB, a.Dialect)

	return nil
}

// Version declares the routes of version n, served under /v{n}: app.Version(1, routes.V1).
func (a *App) Version(n int, routes func(r *Router, app *App)) {
	routes(&Router{version: n, app: a}, a)
}

// Seeds adds the seeds that orbel db seed runs: app.Seeds(users.Seed).
func (a *App) Seeds(seeds ...func(ctx context.Context, seed *data.Seeder) error) {
	a.seeds = append(a.seeds, seeds...)
}

// Seed runs the seeds in the storage, until one fails, and returns the number of rows inserted in each table.
func (a *App) Seed(ctx context.Context) (map[string]int, error) {
	seeder := data.NewSeeder(a.Storage)

	for _, seed := range a.seeds {
		if err := seed(ctx, seeder); err != nil {
			return seeder.Counts(), err
		}
	}

	return seeder.Counts(), nil
}

// Routes lists the routes in the order they were declared.
func (a *App) Routes() []*Route {
	return a.routes
}

func newLogger(level string) (*slog.Logger, error) {
	var lowest slog.Level

	if err := lowest.UnmarshalText([]byte(cmp.Or(strings.ToLower(level), "info"))); err != nil {
		return nil, fmt.Errorf("orbel: unknown LOG_LEVEL %q: use debug, info, warn or error", level)
	}

	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lowest})), nil
}
