// Package orbel is a framework for JSON APIs that are built to run in production: versioned routes, validation,
// typed inputs and responses, and errors as RFC 9457 problem details.
package orbel

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"iter"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/orbelhq/go-framework/cache"
	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/internal/validation"
	"github.com/orbelhq/go-framework/store"
)

// Version is the version of Orbel.
const Version = "1.1.0"

// App is an Orbel API: its configuration, its database, its storage, its cache, its sessions and its routes.
type App struct {
	config   Config
	db       *sql.DB
	dialect  database.Dialect
	storage  *store.Storage
	cache    *cache.Cache
	sessions *Sessions

	routes      []*Route
	tree        *node
	entries     map[string]http.HandlerFunc
	validator   validation.Validator
	tools       []*Route
	toolsByName map[string]*Route
	middlewares []Middleware
	deprecated  map[int]deprecation
	seeds       []func(ctx context.Context, seed *store.Seeder) error
	// routesHandler is the router inside the middlewares of app.Use, built at its first call. A middleware that
	// panics when it is built panics again at each request, which answers 500: no request skips a middleware.
	routesHandler func() http.Handler
	chainBuilt    atomic.Bool
	access        http.Handler
	throttles     map[string]*limiter
	writes        WriteLocker
	versions      map[int]bool
}

// New returns the API of the configuration, each empty field given its default: it opens the database of
// DatabaseURL, if any, and keeps the tables of the stores in it with StoreInDatabase.
//
//	cfg, err := orbel.LoadConfig(".env")
//	app, err := orbel.New(cfg)
func New(cfg Config) (*App, error) {
	cfg = cfg.withDefaults()

	if err := cfg.check(); err != nil {
		return nil, err
	}

	app := assemble(cfg)
	if err := app.useDatabase(); err != nil {
		return nil, err
	}

	app.validator = validation.Validator{Unique: app.storage.Unique, Exists: app.storage.Exists}

	return app, nil
}

// assemble is the API of a checked configuration, without its database.
func assemble(cfg Config) *App {
	app := &App{
		config: cfg, storage: store.NewStorage(cfg.StoragePath), cache: cache.New(cfg.CachePath),
		throttles: map[string]*limiter{}, versions: map[int]bool{}, deprecated: map[int]deprecation{}, tree: newNode(),
		writes: cmp.Or[WriteLocker](cfg.WriteLocker, newWriteLocks()),
	}
	app.sessions = &Sessions{
		store:    cmp.Or[SessionStore](cfg.SessionStore, app.cache),
		lifetime: cfg.SessionLifetime, cookies: cfg.SessionCookie,
	}
	app.routesHandler = sync.OnceValue(app.wrapRoutes)
	app.entries = app.builtins()
	app.access = accessLog{logger: cfg.Logger, next: app.dispatch}

	return app
}

// useDatabase opens DatabaseURL, if set, and stores the tables in it with StoreInDatabase.
func (a *App) useDatabase() error {
	if a.config.DatabaseURL == "" {
		return nil
	}

	db, dialect, err := openDatabase(a.config.DatabaseURL, a.config.DatabaseMaxConnections)
	if err != nil {
		return err
	}

	a.db, a.dialect = db, dialect
	a.storeInDatabase()

	return nil
}

// openDatabase opens the database of the URL with a pool of at most n connections, and stops when it does not answer
// within connectTimeout.
func openDatabase(databaseURL string, n int) (*sql.DB, database.Dialect, error) {
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	defer cancel()

	db, dialect, err := database.Open(ctx, databaseURL)
	if err != nil {
		return nil, nil, err
	}

	limitPool(db, n)

	return db, dialect, nil
}

// connectTimeout is how long New waits for the database to answer: a server that is down stops the start, it does
// not hang it.
const connectTimeout = 10 * time.Second

// The lifetimes of a connection of the pool: a database or a proxy that closes the connections it finds old or idle
// would otherwise hand a dead one to a request.
const (
	connectionLifetime = 30 * time.Minute
	connectionIdleTime = 5 * time.Minute
)

// limitPool keeps at most n connections open, all of them ready for the next request, and renews each one before a
// database or a proxy drops it.
func limitPool(db *sql.DB, n int) {
	db.SetMaxOpenConns(n)
	db.SetMaxIdleConns(n)
	db.SetConnMaxLifetime(connectionLifetime)
	db.SetConnMaxIdleTime(connectionIdleTime)
}

// storeInDatabase keeps the tables of the stores in the database with StoreInDatabase.
func (a *App) storeInDatabase() {
	if a.config.StoreInDatabase {
		a.storage = store.NewSQLStorage(a.db, a.dialect)
	}
}

// Config returns the configuration of the API, its defaults given.
func (a *App) Config() Config {
	cfg := a.config
	cfg.TrustedProxies = slices.Clone(cfg.TrustedProxies)
	cfg.Hosts = slices.Clone(cfg.Hosts)

	return cfg
}

// DB returns the database of DatabaseURL, or nil without one.
func (a *App) DB() *sql.DB {
	return a.db
}

// Dialect returns the SQL dialect of the database: database.SQLite, database.Postgres or database.MySQL, or nil
// without one.
func (a *App) Dialect() database.Dialect {
	return a.dialect
}

// Storage returns where the stores keep their tables: store.NewTable[User](app.Storage()).
func (a *App) Storage() *store.Storage {
	return a.storage
}

// Cache returns the cache of the API.
func (a *App) Cache() *cache.Cache {
	return a.cache
}

// Sessions returns the sessions of the API.
func (a *App) Sessions() *Sessions {
	return a.sessions
}

// Version declares the routes of version n, served under /v{n}, with a function for each domain:
// app.Version(1, users.Routes, products.Routes). Each function has a router of its own, whose Use holds for it only.
//
// It panics on a version below 1 or declared twice.
func (a *App) Version(n int, routes ...func(r *Router, app *App)) {
	if n < 1 || a.versions[n] {
		panic(fmt.Sprintf("orbel: version %d is below 1 or declared twice", n))
	}

	a.mustDeclare("a version is declared")
	a.versions[n] = true

	a.declare(n, routes)
}

// declare runs each function of the routes of version n.
func (a *App) declare(n int, routes []func(r *Router, app *App)) {
	for _, declareRoutes := range routes {
		declareRoutes(&Router{version: n, app: a}, a)
	}
}

// AddSeeds adds the seeds that orbel db seed runs: app.AddSeeds(users.Seed).
func (a *App) AddSeeds(seeds ...func(ctx context.Context, seed *store.Seeder) error) {
	a.seeds = append(a.seeds, seeds...)
}

// Seed runs the seeds in the storage, until one fails, and returns the number of rows inserted in each table.
func (a *App) Seed(ctx context.Context) (map[string]int, error) {
	seeder := store.NewSeeder(a.storage)

	var err error

	for i := 0; i < len(a.seeds) && err == nil; i++ {
		err = a.seeds[i](ctx, seeder)
	}

	return seeder.Counts(), err
}

// Routes gives the routes in the order they were declared.
func (a *App) Routes() iter.Seq[*Route] {
	return slices.Values(a.routes)
}
