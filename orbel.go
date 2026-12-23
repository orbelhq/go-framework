// Package orbel is a framework for JSON APIs that are built to run in production: versioned routes, validation,
// typed inputs and responses, and errors as RFC 9457 problem details.
package orbel

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"slices"
	"time"

	"github.com/orbelhq/go-framework/v2/cache"
	"github.com/orbelhq/go-framework/v2/database"
	"github.com/orbelhq/go-framework/v2/store"
)

// Version is the version of Orbel.
const Version = "2.1.0"

// App is an Orbel API: its configuration, its storage, its cache, its sessions and its routes.
type App struct {
	config   Config
	db       *database.DB
	storage  *store.Storage
	cache    *cache.Cache
	sessions *Sessions
	keys     *idempotencyKeys

	middlewares []Middleware
	routes      []*Route
	tree        *node
	versions    map[int]*version
	tools       map[string]*Route
	seeds       []Seed
	problems    []ProblemRule
	checks      []Check
	throttles   int

	// errs are the mistakes of the declaration, which stop the start; the API is built once it ended.
	errs    []error
	isBuilt bool
	entries map[string]http.HandlerFunc
	handler http.Handler
	access  http.Handler
}

// Seed inserts rows for development: a function of database/seeds.
type Seed func(ctx context.Context, seeder *store.Seeder) error

// New returns the API of the configuration, each empty field given its default, with what the declaration gives it: its
// middlewares, its versions and its seeds. It opens the database first, and returns every mistake of the declaration in
// one error: a path declared twice, a rule unknown, a type of the path that its handler does not take.
//
//	cfg, err := orbel.LoadConfig(".env")
//	app, err := orbel.New(cfg, bootstrap.API)
//
// with, in bootstrap/routes.go:
//
//	func API(app *orbel.App) {
//		app.Use(app.Throttle(60, time.Minute))
//		app.Version(1, users.Routes(app), products.Routes(app))
//		app.Seeds(seeds.Users, seeds.Products)
//	}
func New(cfg Config, declare func(app *App)) (*App, error) {
	cfg = cfg.withDefaults()
	if err := cfg.check(); err != nil {
		return nil, err
	}

	db, err := openDatabase(cfg)
	if err != nil {
		return nil, err
	}

	app := assemble(cfg, db)
	if err := errors.Join(app.declare(declare), app.build()); err != nil {
		return nil, errors.Join(err, db.Close())
	}

	return app, nil
}

// declare runs the declaration of the API. A struct that is no model stops the start with an error, as a wrong route
// does; another panic is a bug, whose stack Go shows.
func (a *App) declare(declaration func(app *App)) (err error) {
	defer func() {
		value := recover()

		mistake, isModel := value.(*store.ModelError)
		if value != nil && !isModel {
			panic(value)
		}

		if isModel {
			err = mistake
		}
	}()

	declaration(a)

	return nil
}

// assemble is the API of a checked configuration, before its declaration.
func assemble(cfg Config, db *database.DB) *App {
	files, storage := cache.New(cfg.CachePath), store.New(db)

	return &App{
		config: cfg, db: db, storage: storage, cache: files,
		tree: newNode(segment{}), versions: map[int]*version{}, tools: map[string]*Route{},
		sessions: &Sessions{
			store: cachedSessions{files}, lifetime: min(cfg.SessionLifetime, longestSession), cookies: cfg.SessionCookie,
		},
		keys: &idempotencyKeys{storage: storage, dialect: db.Dialect, lifetime: cfg.IdempotencyLifetime},
	}
}

// build ends the declaration: it returns its mistakes, or wraps the routes in the middlewares.
func (a *App) build() error {
	a.isBuilt = true
	a.entries = a.builtins()
	a.handler = wrap(http.HandlerFunc(a.serveRoutes), a.middlewares)
	a.access = accessLog{logger: a.config.Logger, level: a.config.AccessLogLevel.Level(), next: a.dispatch}

	return errors.Join(append(a.errs, a.checkKeys())...)
}

// refuse keeps a mistake of the declaration for New to return.
func (a *App) refuse(format string, values ...any) {
	a.errs = append(a.errs, fmt.Errorf("orbel: "+format, values...))
}

// mustDeclare panics once the API is built: what is declared then would never run.
func (a *App) mustDeclare(name string) {
	if a.isBuilt {
		panic("orbel: call " + name + " in the function given to orbel.New: the API is already built")
	}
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

// openDatabase opens the database of the configuration, and stops when it does not answer within connectTimeout. Its
// pool keeps at most DatabaseMaxConnections connections open, all of them ready for the next request, and renews each
// one before a database or a proxy drops it.
func openDatabase(cfg Config) (*database.DB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	defer cancel()

	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(cfg.DatabaseMaxConnections)
	db.SetMaxIdleConns(cfg.DatabaseMaxConnections)
	db.SetConnMaxLifetime(connectionLifetime)
	db.SetConnMaxIdleTime(connectionIdleTime)

	return db, nil
}

// Use adds middlewares around every route, the first one outermost. They also see the 404, 405 and OPTIONS answers, but
// not the probes. Each is called once, when the API starts, and wraps a tool call of POST /mcp once, with its message.
func (a *App) Use(middlewares ...Middleware) {
	a.mustDeclare("Use")
	a.middlewares = append(a.middlewares, middlewares...)
}

// SessionStore keeps the sessions in a store that the instances of the API share, rather than in its cache:
//
//	app.SessionStore(orbel.NewDatabaseSessions(app))
func (a *App) SessionStore(sessions SessionStore) {
	a.mustDeclare("SessionStore")
	a.sessions.store = sessions
}

// Problems gives a problem to the errors of the domains that import nothing of Orbel:
//
//	app.Problems(orbel.ProblemIs(domain.ErrClosed, 409), orbel.ProblemOf[*domain.MissingError](404))
//
// The client reads the message of the error as its detail. The first rule that knows an error answers it.
func (a *App) Problems(rules ...ProblemRule) {
	a.mustDeclare("Problems")

	for _, rule := range rules {
		if err := cmp.Or(rule.check(), rule.checkTwin(a.problems)); err != nil {
			a.refuse("%w", err)
		}

		a.problems = append(a.problems, rule)
	}
}

// Seeds adds the seeds that orbel db seed runs, in their order.
func (a *App) Seeds(seeds ...Seed) {
	a.mustDeclare("Seeds")
	a.seeds = append(a.seeds, seeds...)
}

// Seed runs the seeds in one transaction, and returns the number of rows inserted in each table: on an error, none is
// kept.
func (a *App) Seed(ctx context.Context) (map[string]int, error) {
	seeder := store.NewSeeder(a.storage)

	err := a.storage.Transaction(ctx, func(ctx context.Context) error {
		var err error

		for i := 0; i < len(a.seeds) && err == nil; i++ {
			err = a.seeds[i](ctx, seeder)
		}

		return err
	})
	if err != nil {
		return nil, err
	}

	return seeder.Counts(), nil
}

// Config returns the configuration of the API, its defaults given.
func (a *App) Config() Config {
	cfg := a.config
	cfg.TrustedProxies = slices.Clone(cfg.TrustedProxies)
	cfg.Hosts = slices.Clone(cfg.Hosts)

	return cfg
}

// Storage returns the tables of the API: store.NewTable[User](app.Storage()).
func (a *App) Storage() *store.Storage {
	return a.storage
}

// DB returns the database of the API, for its pool; a query goes through Storage().Connection, which knows the
// transaction it is in.
func (a *App) DB() *database.DB {
	return a.db
}

// Cache returns the cache of the API.
func (a *App) Cache() *cache.Cache {
	return a.cache
}

// Sessions returns the sessions of the API.
func (a *App) Sessions() *Sessions {
	return a.sessions
}

// Uploads returns the files that the clients of the API sent.
func (a *App) Uploads() *Uploads {
	return &Uploads{folder: a.config.UploadPath}
}

// Endpoints gives the mounted routes in the order they were declared.
func (a *App) Endpoints() iter.Seq[*Route] {
	return slices.Values(a.routes)
}

// Close closes the database. Run closes it when it ends.
func (a *App) Close() error {
	return a.db.Close()
}

// defaultMaxConnections is the most connections to the database without DATABASE_MAX_CONNECTIONS.
const defaultMaxConnections = 25

// checkPool tells whether the pool can hold a connection.
func (c Config) checkPool() error {
	if c.DatabaseMaxConnections < 1 {
		return fmt.Errorf("orbel: DatabaseMaxConnections must be 1 or more, not %d", c.DatabaseMaxConnections)
	}

	return nil
}
