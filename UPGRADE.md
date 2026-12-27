# Upgrade guide

Each version that requires a change in your code has a section here, newest first.
Patch releases never need one.

## From 2.x to 3.0

The module is `github.com/orbelhq/go-framework/v3`: change the path in `go.mod` and in every import.

### The domains

Orbel finds the domains itself: a folder of `internal/` with a function `Module`, or else `Routes`, is served.

1. Delete `bootstrap/routes.go`.
2. In `bootstrap/app.go`, rename the function `API` to `configure`, and delete its call of `routes(app)`.
3. Add the line `//go:generate go run github.com/orbelhq/go-framework/v3/cmd/domains ..` above `configure`.
4. Run `go generate ./...`: it writes `bootstrap/domains_gen.go`, which holds `API`. Commit it, and run the command again
   when you write a domain or an entry by hand; the `orbel make` commands do it for you.

```go
// 2.x, bootstrap/routes.go
func routes(app *orbel.App) {
	app.Version(1, users.Routes(app), orders.Module(app))
	app.Version(2, users.RoutesV2(app), orders.Module(app))
	app.Routes(payments.Routes(app))
}

// 3.0, bootstrap/app.go
func configure(app *orbel.App) {
	app.Versions(2)
	app.Routes(payments.Webhooks(app))
}
```

- `app.Versions(2)` opens versions 1 and 2, before any line that names one, such as `app.Deprecate(1, ...)`. A project with
  version 1 alone writes it only before such a line.
- In version 2, a domain answers with its `RoutesV2` or its `ModuleV2`, or else as in version 1. One that must leave
  version 2 has a `RoutesV2` that returns `nil`.
- Rename the function of the routes without a version to `Webhooks`: `Routes` is served under each version.
- `app.Version(1, routes)` stays, for a test that has no folder of domains.
- `orbeltest.New` fails while `bootstrap/domains_gen.go` is not up to date, as `orbel check` does.

### The layer interfaces

In a domain in layers, the folder `http` is now `interfaces`, the name that it has in every language. A flat domain changes
nothing, nor do the paths of the API.

1. Rename each folder `internal/<domain>/http` to `internal/<domain>/interfaces`, and its package to `interfaces`.
2. Change its import and its name in the `module.go` of the domain.

`orbel check` refuses a folder `http` of a domain, whose files would leave the rules of the layers. Inside a layer, such
as `infrastructure/http` for the client of another API, the name is free.

### The dialect

The upsert is a method of the dialect: `database.OnConflict(dialect, "id", "count = ?")` is written
`dialect.OnConflict("id", "count = ?")`. No type of a project can implement `database.Dialect` any more: use
`database.SQLite`, `database.Postgres` or `database.MySQL`, or `app.DB().Dialect`.

### Routes

A route and a group are values: each of their methods returns a changed copy. A chain in `orbel.Routes{...}` stays as it
is; elsewhere, keep what the last call returns. The compiler does not see a result that is lost:

```go
// 2.x
route := orbel.Get("/users", users.List)
route.Summary("List the users")

// 3.0
route := orbel.Get("/users", users.List)
route = route.Summary("List the users")
```

| 2.x | 3.0 |
| --- | --- |
| `*orbel.Route`, `*orbel.RouteGroup` | `orbel.Route`, `orbel.RouteGroup` |
| `for route := range app.Endpoints()`, a `*orbel.Route` | An `orbel.Description` |
| `route.Describe().Summary`, `route.String()` | `route.Summary`, `route.Method + " " + route.Path` |

## From 2.9 to 2.10

The API runs as before; `orbel check` refuses more code. Where it now says no:

- `store.NewTable(app.Storage())` or `app.DB().QueryContext(...)` in `routes.go`, `module.go`, `jobs.go` or `bootstrap/`: move
  it to the service, or to an adapter of `infrastructure/`, that receives the `*store.Storage`.
- A handler that holds the `*orbel.App`, or that reads a table by a field or a method of its service: write a method of the
  service that answers the model.
- A file of queries, such as `search.go`, that the routes or the handler use: call it from the service. For a query of another
  domain, call its service.
- An adapter that `module.go` gives to `http/`, or a port that `http/` calls: write the use case between them.
- An adapter whose constructor gives another type than its own or its port, such as `any`: give its own type.

## From 2.7 to 2.8

Code that calls `Raw` on a `*sql.Conn` of PostgreSQL or MySQL, for the `COPY` of pgx for example, asks the connection of
the driver to `database.DriverConn`. The core now holds that connection inside its own:

```go
// Before
connection := driverConn.(*stdlib.Conn)

// After
connection := database.DriverConn(driverConn).(*stdlib.Conn)
```

## From 2.4 to 2.5

Ordinary calls compile as they are. Look at three limits that a project may meet:

- A handler of `app.Handle` reads a body of 1 MiB at most, even inside a larger `http.MaxBytesReader` of its own: raise it
  with `app.Handle("POST", "/hooks", hook).MaxBody(10 << 20)`.
- A request that runs longer than `WRITE_TIMEOUT` less 2 seconds (58 seconds by default) answers `503`, and its context
  ends. Raise `WRITE_TIMEOUT` for a slower route.
- A query of more than 30 seconds is stopped: raise `DATABASE_TIMEOUT`, or set `0` for no limit.

`app.Handle` returns a value and `database.Open` takes options: only code that keeps one of them in a variable or an
interface of its old signature needs the new one.

## From 2.1 to 2.2

Nothing changes in the API of the framework. A request is read more strictly: of a query key sent twice, the last value
counts and no longer the first one, a number is written as in JSON, and an email address has a domain with a dot.

## From 2.0 to 2.1

Nothing changes in the API of the framework. Two mistakes no longer pass:

- An error listed twice in `app.Problems` stops the start: keep one problem.
- A client that sends its JSON in another charset than UTF-8 converts it first.

## From 1.x to 2.0

Orbel 2 changes how an application is written. The names of 1.x have no alias: start from the skeleton of 2.0, then move
your domains into it one by one. `orbel make resource` writes a domain to compare with, and `orbel check` names what is
left behind. The JSON that your clients read keeps its shape, `{"data": ...}` and `{"data": [...], "meta": {...}}`, but a
taken value answers `422` with its field instead of `409`.

The module is `github.com/orbelhq/go-framework/v2`: change the path in `go.mod` and in every import.

### A domain is flat

`internal/users/{interfaces,application,domain,infrastructure}` and the façade become one package with a file per role:

| 1.x | 2.0 |
| --- | --- |
| `interfaces/routes.go`, `users.Routes` | `routes.go`, `users.Routes(app)`, a list of routes |
| `interfaces/handler.go` | `handler.go` |
| `interfaces/response.go` | `response.go` |
| `application/params.go` | `params.go` |
| `application/service.go` and the façade `users.go` | `service.go`, which other domains call |
| `infrastructure/table.go` | A `*store.Table[User]` in the service |
| `domain/user.go` | `user.go` |

A rich domain, such as an aggregate with its states, may keep layers: `domain`, which imports nothing but what computes,
`application`, `infrastructure` and `http`, bound by its `module.go`. `examples/layered` of the skeleton shows one.

### Routes

`bootstrap/app.go` declares the API and `bootstrap/routes.go` lists its domains, in place of `routes/api.go`. The program
gives it to the command, `console.Run(bootstrap.API, os.Args[1:])`:

```go
// 1.x
func API(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Use(app.Throttle("api", 60, time.Minute))
	app.Version(1, v1...)

	return app, nil
}

// 2.0, bootstrap/app.go
func API(app *orbel.App) {
	app.Use(app.Throttle(60, time.Minute))
	routes(app)
}

// 2.0, bootstrap/routes.go
func routes(app *orbel.App) {
	app.Version(1, users.Routes(app))
}
```

| 1.x | 2.0 |
| --- | --- |
| `orbel.Get(r, "/users/{id}", h.Show)` | `orbel.Get("/users/{id:int}", h.Show)`, in an `orbel.Routes` |
| `r.Group("/admin", func(group *orbel.Router) {...})` | `orbel.Group("/admin").Use(...).Routes(...)` |
| `r.ID()`, `r.Int("id")` | A field of the input: `` ID int `path:"id"` `` |
| `(*orbel.Response, error)`, `orbel.Created(r.Location(user.ID), body)` | `(orbel.Created[Response], error)`, `orbel.Created[Response]{Body: body}` |
| `r.CheckPrecondition(current)` | `.Precondition()` on the route, then `h.service.Update(ctx, in, orbel.Precondition(r, NewResponse))` |
| `app.AddSeeds(...)`, `seed.Table(ctx, "users", 20, ...)` | `app.Seeds(...)`, `seeder.Add("users", 20, ...)`, which creates each row through the service |
| `app.Dialect()` | `app.DB().Dialect` |
| `app.Routes()`, the routes of the API | `app.Endpoints()`; `app.Routes(...)` mounts routes without a version |
| `route.Describe().Rules` | `route.Describe().Input`, a JSON Schema |

A client that sends `If-Match` to a write without `.Precondition()` now gets `412`. One that reads what is left of its
limit finds it in `RateLimit: "60-per-60s";a=59;w=42`, where `a` was `RateLimit-Remaining` and `w` `RateLimit-Reset`. One
that compares the whole document of a problem finds an `instance` in it, which names the request. One
that sent a `PATCH` as `application/merge-patch+json` sends `application/json`.

A field of a query string has a `query` tag, and one of the path a `path` tag: `json` names a field of the body only.

### Storage

JSON files are no longer a storage: SQLite is the default, in `storage/database.sqlite`, and `STORAGE_DRIVER` is gone.
`DATABASE_URL` names PostgreSQL or MySQL. Write a migration for each table that lived in `storage/data`.

- The rule `unique=users` becomes `store:"unique"` on the field of the model, with a `UNIQUE` constraint in its migration.
- The rule `exists=products` becomes a read in the service, `products.Find(ctx, id)`, which names the refusal.
- `store.ErrConflict` becomes `*domain.RefusedError` or `*domain.TakenError`, and `*store.NotFoundError`
  `*domain.NotFoundError`.
- The package `failure` of 1.2 becomes `domain`: `domain.Refused("…")` and `domain.NotFound("…")`, with the same answers.
- `Table.Lock(ctx, id)` of 1.2, then a write, becomes `Table.Change(ctx, id, rule)`, which holds the row while the rule
  runs. `Storage.SQLTx(ctx)` becomes `Storage.Connection(ctx)`, the transaction of `ctx` or the database.
- `Config.WriteLocker` is gone: the database holds the row while a write checks it, whichever instance writes.
- `database.Open` returns a `*database.DB`, a `*sql.DB` with its `Dialect`.

### Sessions and uploads

| Before | Now |
| --- | --- |
| `app.Sessions().Start(ctx, data)` | `app.Sessions().Start(ctx, strconv.Itoa(user.ID), data)`, whose account `EndAll` ends everywhere |
| `cfg.SessionStore = store` | `app.SessionStore(store)`, in the function given to `orbel.New` |
| `Delete(ctx, key) error` and `Take` of a store | `Delete(ctx, key) (bool, error)`, true when the key was there |
| `app.Upload(file, "avatars")` | `app.Uploads().Store(file, "avatars")` |

The sessions of 1.x are not read: each client signs in again once. `orbel.NewDatabaseSessions(app)` is a store in the
database, with the migration that it documents.

### Commands and tests

- `orbel check` refuses a Go package out of `bootstrap/`, `bootstrap/middleware/`, `cmd/`, `database/`, `internal/` and
  `tests/`. The code of a `config/` goes to `.env` and `bootstrap/app.go`, that of `routes/` to `bootstrap/routes.go` and to
  the `routes.go` of each domain, and a file at the root to `cmd/`.
- A middleware of `bootstrap/middleware/` uses neither the storage nor a domain: one that needs them goes in that domain,
  on its routes or its group.
- `orbeltest.New(t, bootstrap.API)` gives each test an empty database with the migrations applied, on the engine of
  `DATABASE_URL`. On PostgreSQL and MySQL, create `app_test` beside `app` once, and call no `t.Parallel()`. A function
  after it changes the configuration: `func(cfg *orbel.Config) { cfg.SessionCookie = true }`.
- `cache.Remember(ctx, c, cache.Entry{Key: "users", TTL: time.Hour}, countUsers)` takes the key and the time in one value.
- A middleware of `app.Use` no longer runs again for each tool call of `POST /mcp`. Guard a part of the API with a group,
  not with a middleware that reads the path.
- A script reads `files` and `next` of `orbel make` and `orbel version` with `--json`, in place of `created` and
  `updated`, and `input` of each route of `orbel routes --json` in place of `rules`. The date of a pending migration is
  `null`.

## From 1.1 to 1.2

Update the core in `go.mod` to `v1.2.0` (`go get github.com/orbelhq/go-framework@v1.2.0`). No code has to change,
unless a handler holds a connection of its own while it calls the store or validates, a layer other than infrastructure
reaches the storage or returns a `problem`, an input has rules in a list or a map of structs, or the cache gets a
negative `ttl`: see below.

The API keeps at most 25 connections open to its database, where 1.1 had no limit. Raise it with
`DATABASE_MAX_CONNECTIONS`, keeping the number times the processes of the API under the `max_connections` of the
server. A handler must not hold a connection, an open `*sql.Rows` or a transaction of its own, while the store or the
`unique` and `exists` rules ask for another one: once the pool is full, those requests wait for each other.
`New` also stops when the database does not answer within 10 seconds, where 1.1 waited: start the database first.

The code of a domain, and the cache, may also have to change:

- `orbel check` refuses the storage outside the infrastructure layer of a domain. Move to
  `internal/<domain>/infrastructure` the code of the three other layers that imports `database/sql` or `database` or
  that calls `store.NewTable`, and the code of `domain` that imports `store`.
- `orbel check` refuses the `problem` package outside the interface layer of a domain. In `application`, `domain` and
  `infrastructure`, replace `problem.New(409, "…")` with `failure.Refused("…")` and `problem.New(404, "…")` with
  `failure.NotFound("…")`: the responses stay the same. For another status, return an error there and build the
  `problem.New(status, …)` in the handler of `interfaces`.
- An input with `validate` tags inside a list or a map of structs stops the API when it starts: nothing checked them.
  Remove those tags, and check these values in the handler.
- `PATCH {"name": ""}` runs every rule of the field, since 1.1.1: add `min=1` to each required text of `UpdateParams`,
  for the empty text to be refused.
- `min` and `max` on an object count its entries, which nothing checked: a request that passed may answer `422`.
- A negative `ttl` given to the cache stores a value that has already expired: give 0 to keep a value forever.

SQLite now enforces the foreign keys: deleting a row that another row needs answers `409`, and `ON DELETE CASCADE`
or `SET NULL` now delete or change the child rows that 1.1 kept. Rows that already break them, listed by
`sqlite3 storage/database.sqlite "PRAGMA foreign_key_check"`, stay, but writing such a row again fails. `orbel migrate`
turns the keys off while its files run: a file that deletes or changes a parent row deletes or changes its child rows
itself, since `ON DELETE` and `ON UPDATE` actions do not run there, unlike on PostgreSQL and MySQL. A file after
which more rows have no parent row than before it now fails, on a new database too: fix the file, or apply it with
`?_pragma=foreign_keys(0)`. A `REFERENCES` to a column that is not a key makes every write to its table fail, and
every migration: apply the file that repairs it with `?_pragma=foreign_keys(0)` at the end of `DATABASE_URL`, the
setting that also keeps the keys off for a project that needs them so.

A seed that fails now leaves its table as it was: 1.1 kept the rows before the one that failed. A seed whose rows
have a field with `unique=<table>` fails when it runs a second time, on JSON storage too: empty the table, or delete
`storage/data`, before seeding again. A SQLite transaction begins with the write lock of the database, a transaction
that only reads too, so two transactions wait for each other rather than fail; `?_txlock=deferred` in `DATABASE_URL`
keeps the behaviour of 1.1, and then `Table.Lock` keeps no row.

`orbel make resource` and `orbel make api` write the test of a new domain in
`tests/feature/<package>/<package>_test.go`. To give the older domains the same layout, move the tests of
`internal/<package>/interfaces/` there, in the package `<package>_test`, with `users.Response` and
`users.CreateParams` of the façade in place of the names of the layers.

They write the endpoints of a new domain in `internal/<package>/interfaces/routes.go`, and add `<package>.Routes` to
its version. A project with `routes/v1.go` keeps it. To have `routes/api.go` as the only file of routes:

- Move the function of each domain, `userRoutes`, to its interface layer, as the method `Routes` of its `Handler`, and
  give the façade `internal/users/users.go` the function that the version calls:

  ```go
  // Routes declares the routes of the users: routes/api.go lists them in a version.
  func Routes(r *orbel.Router, app *orbel.App) {
  	interfaces.NewHandler(NewService(app.Storage())).Routes(r)
  }
  ```
- List the domains of each version in `routes/api.go`, write `app.Version(1, v1...)`, and delete `routes/v1.go`:

  ```go
  // v1 is version 1 of the API, served under /v1: the routes of each domain, one line each.
  var v1 = []func(r *orbel.Router, app *orbel.App){
  	users.Routes,
  }
  ```

A script that reads `routes` in `orbel make resource -json` gets `products.Routes`, not `productRoutes`.

## From 1.0 to 1.1

Update the core in `go.mod` to `v1.1.0` (`go get github.com/orbelhq/go-framework@v1.1.0`), then:

- `APP_DEBUG=true` counts only when `APP_ENV` is `local`, `development` or `testing`.
- In debug, list in `APP_HOSTS` each name or address other than localhost that you call the API by:
  `APP_HOSTS=192.168.1.20,api.test`.
- Give `MaxBody(1 << 20)` to each route that takes a JSON body of more than 128 KiB.
- Move a table whose file in `storage/data` nears 8 MiB to a database, with a migration and `STORAGE_DRIVER=database`:
  a create or an update beyond answers `507`.
- For several instances of the API on one database, set `Config.WriteLocker` to locks that they share, such as the
  advisory locks of PostgreSQL, so that `If-Match` holds between them.
- An API whose own pages call `/mcp` from a browser needs its host in `APP_HOSTS`.
- `orbel check` holds the lint rules itself and no longer reads your `.golangci.yml`: keep it for your editor, as a
  copy of `console/golangci.yml` of the core, or delete it. Fix what `orbel check` now lists in tests and under
  `// nolint`, `//gosec:disable` or `//line` comments. Generate code that holds the limits, or keep it in a module of
  its own that the project requires as a published version; move the code of a file with a build constraint, of
  `testdata/`, `vendor/` or a folder replaced in `go.mod`, into the packages of the project, and write in Go the code
  in C or assembly.
- `orbel make resource` and `orbel make api` write the routes of a domain in `routes/<package>.go`, and add them to
  the list `v1Routes` of `routes/v1.go`, or call them at the end of `V1` while the file has no list. Past 8 domains,
  `V1` breaks the lint limits: give `routes/v1.go` the list once, and move the calls of `V1` into it:

  ```go
  // V1 is version 1 of the API: every route is served under /v1.
  func V1(r *orbel.Router, app *orbel.App) {
  	for _, domainRoutes := range v1Routes {
  		domainRoutes(r, app)
  	}
  }

  // v1Routes are the routes of each domain of version 1, one line per domain.
  var v1Routes = []func(r *orbel.Router, app *orbel.App){
  	userRoutes,
  }
  ```
- A script that reads `routes` in `orbel make resource -json` gets `productRoutes`, not `productRoutes(r, app)`.

## From 0.12 to 1.0

Update the core in `go.mod` to `v1.0.0` (`go get github.com/orbelhq/go-framework@v1.0.0`). Nothing else changes.

## From 0.11 to 0.12

Update the core in `go.mod` to `v0.12.0` (`go get github.com/orbelhq/go-framework@v0.12.0`), then:

- The package `data` is `store`: import `github.com/orbelhq/go-framework/store`. `data.Store[T]` and
  `data.NewStore[T]` are `store.Table[T]` and `store.NewTable[T]`; the other names keep theirs
  (`store.Page`, `store.Storage`, `store.MapPage`, `store.SortBy`, `store.ErrConflict`, ...).
- `problem.Newf` is gone: write `problem.New(404, fmt.Sprintf("User %d does not exist.", id))`.
- `orbel.CORS()` is `orbel.CORS("*")`; `orbel.CORS("https://app.example.com")` is unchanged.
- `r.ID()` panics on a route without `{id}`: on `/users/{user_id}`, read `r.Int("user_id")`.
- `orbel make resource` writes a domain in two packages, `internal/products` (model, params, `Service`) and
  `internal/products/productsapi` (handlers, `Response`, test). A domain made before keeps its layout: move its
  handler and response to the API package and call a `Service` to follow the new one.
- `orbel check` has a `strict` step: fix each block nested twice, constructor of more than 2 parameters, vague
  name and linter directive it lists. It reads `.golangci.yml` too: copy the one of the skeleton `orbelhq/go`,
  which enables `cyclop`, `dupl`, `funlen` and `lll` with the limits of AGENTS.md (complexity 3, a duplicated block
  of 150 tokens, 8 statements and 20 lines per function, 120 characters per line, every issue listed) without
  exclusion or `disable` key, then fix what golangci-lint finds.
- Declare every route and middleware before the API serves: `Route.Use`, `app.Version` and a route added after the
  first request panic.
- `Page.Items` is `Page.Entries`, and `orbel.Response.Data` is `orbel.Response.Body`. `Created(location, body)` is
  unchanged.
- `routes.API` takes the configuration: `func API(cfg orbel.Config) (*orbel.App, error)` calls `orbel.New(cfg)`.
  `cmd/api` reads it with `cfg, err := orbel.LoadConfig(".env")`, then `app, err := routes.API(cfg)`;
  `console.Run(routes.API, os.Args[1:])` and `orbeltest.New(t, routes.API)` stay as they are.
- `app.Storage`, `app.Cache`, `app.Sessions`, `app.DB` and `app.Dialect` are methods:
  `users.NewHandler(app.Storage())`, `app.Sessions().Start(...)`. `app.Log`, `app.Debug` and `app.Name` are
  `app.Config().Logger`, `app.Config().Debug` and `app.Config().Name`; `app.Env` is gone: read a setting of the
  project with `config.Load(".env")`. `app.Seeds(...)` is `app.AddSeeds(...)`.
- `orbel.New()` takes the configuration: `orbel.New(cfg)`; `orbel.New(orbel.Config{})` gives every setting its
  default. `app.Routes()` gives an iterator: `for route := range app.Routes()`, and
  `slices.Collect(app.Routes())` for a slice.
- No setting is read after `New`: a test that called `t.Setenv("UPLOAD_PATH", ...)`, `HOST`, `PORT` or
  `APP_VERSION` once the API was built sets `cfg.UploadPath`, `cfg.Address` or `cfg.Version` in its builder.
- `SESSION_LIFETIME` of 0 or less or of more than 9223372036 seconds, a `PORT` that is not a number from 0 to
  65535, and `STORAGE_DRIVER=database` without `DATABASE_URL` are errors of `orbel.LoadConfig`.
- A test that changed `app.Log`, `app.Debug` or `app.RateCounter` after `New` sets `cfg.Logger`, `cfg.Debug` or
  `cfg.RateCounter` before it, in the builder given to `orbeltest.New`.
- `STORAGE_DRIVER` is `json` or `database`; any other value is an error.
- The session cookie is now `__Host-orbel_session`, and `orbel_session` is no longer read: browsers sign in again
  once. A client that reads or sets the cookie by name takes the new one.
- `data.Nullable[T]` is `nullable.Value[T]`: import `github.com/orbelhq/go-framework/nullable` in the params of
  each resource that has one (`make resource` writes it so).
- A client that sends a whole number with a fraction to an integer field (`36.0`) gets a `422`: send `36`.
- `database.Open` and `database.OpenForMigrations` take a context first: `database.Open(ctx, url)`. They ping the
  database, so a test or a program that opens one that is down gets the error at once.
- Two routes of the same method whose paths match the same requests, such as `/users/{id}` and `/users/{user_id}`,
  and a malformed parameter such as `{id` now panic when the API starts: remove the second route or fix the path.
- `validation` and `mcp` moved under `internal/`: a project that imported them uses the `validate` tags of its
  input struct and `Route.MCP()` instead.
- `Route.Describe()` returns a `Description` (`Summary`, `Handler`, `Rules`) instead of three values.
- `data.Table`, `data.Row` and `Storage.Table` are no longer exported: use `store.NewTable[T]`.
- `r.Session().Data["user_id"]` becomes a struct read with `r.Session().Decode(&account)`; `Sessions.Start` takes
  that struct.
- `app.Sessions.End(ctx, r.Session().Token)` becomes `app.Sessions().End(ctx, r.Session())`.
- A `POST` handler that creates a resource returns `orbel.Created(r.Location(user.ID), NewResponse(user))`;
  a plain value answers `200`. `make resource` writes it so.
- `r.SetCookie(cookie)` becomes a result: `return (&orbel.Response{Data: token}).WithCookie(cookie), nil`, or
  `new(orbel.Response).WithCookie(app.Sessions().ExpiredCookie())` on logout (`204`).
- `session.Token` is a method: `session.Token()`. `session.CSRF()` is `session.CSRFToken()`,
  `orbel.SessionCookie` is `orbel.SessionCookieName`, and `Sessions.Cookie(nil)` is `Sessions.ExpiredCookie()`.
- In `data`: `data.Paginated[T]` is `data.Page[T]`, whose `Page` field is `Request`; the page asked,
  `data.Page`, is `data.PageRequest` (`r.Page()` returns it); `data.DefaultSize` and `data.MaxSize` are
  `data.DefaultPageSize` and `data.MaxPageSize`; `store.Get(ctx, id)` is `store.Find(ctx, id)`.
- Routes are declared by typed handlers: `orbel.Get(r, "/users/{id}", user.Get)` replaces
  `r.Get("/users/{id}", user.Get)`, and likewise `orbel.Post`, `Put`, `Patch` and `Delete`. A handler takes its
  validated input and returns its output: `func (h *Handler) Create(r *orbel.Request, params CreateParams)
  (*orbel.Response, error)`. `.Input(...)` and `orbel.Input[T](r)` are gone: the type of `params` gives the
  rules. A handler without input takes `orbel.None` (`func (h *Handler) Get(r *orbel.Request, _ orbel.None)
  (Response, error)`), and one that answers 204 returns `orbel.None{}`; a nil pointer also answers 204.
- `.Paginated()` is gone: a handler that returns a `data.Page[T]` answers a page, reads `?page=` and `?per_page=`
  and documents them; any other route leaves them to its input. `Returns(example)` only gives the example: the
  schema of the response comes from the output type of the handler, or from the example for `any` and
  `*orbel.Response`.
- `orbel.Handler` is gone: a handler is an `orbel.HandlerFunc[In, Out]`. Regenerate a resource with
  `orbel make resource` to see the new handler and routes.
- A `PATCH`, `PUT` or `DELETE` that must honour `If-Match` reads the resource and calls
  `r.CheckPrecondition(NewResponse(user))` before it changes it (see the handler of `make resource`).
- `users.Paginate(ctx, r.Page(), map[string]any{"name": name, "sort": sort})` becomes
  `users.Paginate(ctx, r.Page(), UserFilter{Name: name}, data.SortBy(sort))`, with a filter struct whose json tags
  are fields of the model (`omitempty` to leave a field out); `First` takes the same filter. A filter or a sort on
  a field the model does not have is now an error.
- `database.Open` returns a `database.Dialect` instead of a string, and `database.Migrate`,
  `data.NewSQLStorage` and `app.Dialect()` use it: `data.NewSQLStorage(db, "sqlite")` becomes
  `data.NewSQLStorage(db, database.SQLite)`; read its name with `app.Dialect().Name()`.
- `err.Headers = map[string]string{"Retry-After": "30"}` on a `problem.Error` becomes
  `problem.New(503, "...").WithHeader("Retry-After", "30")`; `err.Extensions = ...` can become
  `.WithExtension(name, value)`. `err.Body()` is `err.Document()`; `problem.Title` is gone.
- `cache.Remember(ctx, c, key, ttl, func() (T, error) {...})` takes `func(ctx context.Context) (T, error)`.
- The request log needs `LOG_LEVEL=debug` (the skeleton's `.env.example` sets it); `APP_DEBUG` no longer turns it
  on.
- `app.Deprecate(n, ...)` comes after `app.Version(n, ...)`, as `orbel version deprecate` writes it; a sunset
  before the deprecation date panics.
- A test that gave `orbeltest` an odd number of header strings fails: give each header its value.
- `app.Throttle` takes a name first: `app.Use(app.Throttle("api", 60, time.Minute))`,
  `.Use(app.Throttle("login", 5, time.Minute))`. Give each throttle its own snake_case name; its window is a whole
  number of seconds.
- `Throttle` counts in memory: each instance of the API counts on its own. Behind a load balancer, set
  `Config.RateCounter` to a counter on a store the instances share. Its keys hold the IP address of each client, or
  its /64 network, in clear: keep that store as private as the logs of the API.
- The commands are words: `make:resource` is `make resource`, `migrate:status` is `migrate status`, `db:seed`
  is `db seed`, and the others alike. Flags go before the arguments: `orbel make resource -json Product name:string`.
- `database.Create` is now `database.NewMigration`.
- A seed returns its error: `func Seed(ctx context.Context, seed *data.Seeder) error` ends with
  `return seed.Table(ctx, "users", 20, ...)`; `Seeder.Err` is gone.
- `app.Run()` takes the context that stops it: `cmd/api` writes
  `ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`, `defer stop()`, then
  `app.Run(ctx)`.
- `orbel check` runs the tests with `-race`: the machine needs cgo and a C compiler (`gcc` or `clang`).
- `orbel up`, `orbel logs` and `orbel down` take no arguments: `orbel logs -f api` becomes
  `docker compose logs --follow api`.
- `config.Env.Bool(name, fallback)` returns an error for a value that is not a boolean.
- A script that reads the errors of `orbel` on the standard output reads them on the standard error; with
  `-json` it reads the key `error` of the JSON object. The messages start in lower case.
- `console.New`, `console.Console` and `console.Runner` are no longer exported: `console.Run` is the command.
- The console reads and writes inside the project folder only: the document of `orbel make api` and the file of
  `orbel openapi -output` are paths in the project, such as `docs/openapi.json`; an absolute path or a path with
  `..` is refused. Copy a document from elsewhere into the project first.
- A JSON table whose file holds a key that is not an id (`{"note": null}`) is an error, `is not a JSON table`,
  instead of a table that skips that key. Remove such keys from `storage/data/*.json`.
- `LoadConfig` reports the first wrong setting of `.env` only: fix it, then start again to see the next one. The errors
  of `config.Env` start with `config:` instead of `orbel:`.
- The ETag of every response changes once (its JSON escapes `<`, `>` and `&` and ends without a newline): a client
  that kept an ETag gets one `412` on `If-Match`, then reads the resource again.
- `orbel make` and `orbel version` need the `go.mod` of the project instead of taking the module `app`.
- `Run` logs the message `serving` with the attributes `name` and `address`: a filter on `Serving` reads them.
- The core runs on Linux and macOS; Windows is not supported (develop in WSL or in Docker).
- A table of a model ending in `y` after a consonant, or in `s`, `x`, `z`, `ch` or `sh`, takes the English plural:
  `Category` is `categories`, not `categorys`. Rename such a table in a migration.
