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
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/orbelhq/go-framework/cache"
	"github.com/orbelhq/go-framework/config"
	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/problem"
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
	seeds       []func(ctx context.Context, seed *data.Seeder)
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
		Debug:   env.Bool("APP_DEBUG") && env.Get("APP_ENV", "production") != "production",
		Storage: data.NewStorage(env.Get("STORAGE_PATH", "storage/data")),
		Cache:   cache.New(env.Get("CACHE_PATH", "storage/cache")),
		Log:     set.logger,
		proxies: set.proxies,
	}
	app.Sessions = &Sessions{cache: app.Cache, lifetime: set.lifetime, cookies: env.Bool("SESSION_COOKIE")}
	app.chain = http.HandlerFunc(app.route)

	if err := app.useDatabase(); err != nil {
		return nil, err
	}

	return app, nil
}

// settings are the values of .env that New checks.
type settings struct {
	logger   *slog.Logger
	lifetime time.Duration
	proxies  []netip.Prefix
}

// readSettings reads LOG_LEVEL, SESSION_LIFETIME and TRUSTED_PROXIES, and returns every one that is wrong.
func readSettings(env config.Env) (settings, error) {
	logger, logErr := newLogger(env.Get("LOG_LEVEL", "info"))
	lifetime, lifetimeErr := env.Int("SESSION_LIFETIME", 7200)

	// A lifetime of 0 or less would keep the sessions in the cache forever.
	if lifetimeErr == nil && lifetime < 1 {
		lifetimeErr = fmt.Errorf("orbel: SESSION_LIFETIME must be 1 second or more, not %d", lifetime)
	}

	proxies, proxiesErr := trustedProxies(env.Get("TRUSTED_PROXIES", ""))
	set := settings{logger: logger, lifetime: time.Duration(lifetime) * time.Second, proxies: proxies}

	return set, errors.Join(logErr, lifetimeErr, proxiesErr)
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

// Seeds adds the seeds that orbel db:seed runs: app.Seeds(users.Seed).
func (a *App) Seeds(seeds ...func(ctx context.Context, seed *data.Seeder)) {
	a.seeds = append(a.seeds, seeds...)
}

// Seed runs the seeds in the storage and returns the number of rows inserted in each table.
func (a *App) Seed(ctx context.Context) (map[string]int, error) {
	seeder := data.NewSeeder(a.Storage)

	for _, seed := range a.seeds {
		if seeder.Err() == nil {
			seed(ctx, seeder)
		}
	}

	return seeder.Counts(), seeder.Err()
}

// Routes lists the routes in the order they were declared.
func (a *App) Routes() []*Route {
	return a.routes
}

// Run serves the API on HOST and PORT, 127.0.0.1:8000 by default, until an interrupt or SIGTERM: then it lets the
// requests in flight finish, for up to 10 seconds, and closes the database. Only this computer reaches the API
// unless HOST says otherwise, such as HOST=0.0.0.0 in a container.
func (a *App) Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	listener, err := net.Listen("tcp", net.JoinHostPort(a.Env.Get("HOST", "127.0.0.1"), a.Env.Get("PORT", "8000")))

	if err != nil {
		return err
	}

	return a.serveOn(ctx, listener)
}

// serveOn serves the API on the listener until ctx ends or the server fails, then shuts it down.
func (a *App) serveOn(ctx context.Context, listener net.Listener) error {
	server := a.server(listener.Addr().String())
	failed := make(chan error, 1)

	go func() { failed <- server.Serve(listener) }()
	go a.pruneCache(ctx, time.Hour)

	a.Log.Info("Serving " + a.Name + " on http://" + listener.Addr().String())

	select {
	case err := <-failed:
		return errors.Join(err, a.closeDB())
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return errors.Join(server.Shutdown(shutdown), a.closeDB())
}

// server serves the API with timeouts, so that a slow client cannot hold a connection forever.
func (a *App) server(address string) *http.Server {
	var handler http.Handler = a

	host, _, _ := net.SplitHostPort(address)

	switch {
	case loopback(host) && a.Debug:
		handler = a.localOnly()
	case !loopback(host) && a.Debug:
		a.Log.Warn("APP_DEBUG shows /docs, /openapi.json and the internal errors to every network: " +
			"set APP_ENV=production, or HOST=127.0.0.1")
	}

	return &http.Server{
		Addr: address, Handler: handler, ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: time.Minute, WriteTimeout: time.Minute, IdleTimeout: 2 * time.Minute,
	}
}

// localOnly answers 421 to a request whose Host is not this computer: in debug on 127.0.0.1, a page of another
// site whose DNS name was rebound to 127.0.0.1 can never read the API, its /docs or its errors. Out of debug, a
// proxy of the same computer may forward any Host.
func (a *App) localOnly() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)

		if err != nil {
			host = r.Host
		}

		if !loopback(host) {
			r = withRequestID(w, r)
			a.writeError(w, r, problem.New(http.StatusMisdirectedRequest, "This API only answers on localhost."))

			return
		}

		a.ServeHTTP(w, r)
	})
}

// loopback tells whether the host is this computer: localhost or a loopback address.
func loopback(host string) bool {
	address, err := netip.ParseAddr(strings.Trim(host, "[]"))

	return strings.EqualFold(host, "localhost") || err == nil && address.Unmap().IsLoopback()
}

// pruneCache removes the expired entries of the cache at each interval while the API runs.
func (a *App) pruneCache(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		if err := a.Cache.Prune(ctx); err != nil && ctx.Err() == nil {
			a.Log.Warn("The expired entries of the cache could not be removed.", "error", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *App) closeDB() error {
	if a.DB == nil {
		return nil
	}

	return a.DB.Close()
}

func newLogger(level string) (*slog.Logger, error) {
	var lowest slog.Level

	if err := lowest.UnmarshalText([]byte(cmp.Or(strings.ToLower(level), "info"))); err != nil {
		return nil, fmt.Errorf("orbel: unknown LOG_LEVEL %q: use debug, info, warn or error", level)
	}

	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lowest})), nil
}
