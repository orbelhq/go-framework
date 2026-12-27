# Changelog

All notable changes are documented here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- `app.Versions(2)` opens the versions of the API, 1 alone without it. A domain answers in version 2 with its `RoutesV2` or
  `ModuleV2`, or else as in version 1. `orbel routes` names the entries whose version is not open, `pending` in its JSON.
- `orbel check` and `orbeltest.New` refuse a `bootstrap/domains_gen.go` that is not up to date, a domain whose handler
  nothing serves, and an entry without a version, such as `RoutesV1`.

### Changed

- **Breaking:** the layer of a domain that faces the client is `interfaces`, no longer `http`. `orbel check` refuses the
  former folder. See [UPGRADE.md](UPGRADE.md#the-layer-interfaces).
- **Breaking:** Orbel finds the domains in `internal/`: `bootstrap/routes.go` is gone. `go generate ./...` and the commands
  that add a domain write `bootstrap/domains_gen.go`, which holds the function `API`; `bootstrap/app.go` has a function
  `configure` for what the project adds. See [UPGRADE.md](UPGRADE.md#the-domains).
- **Breaking:** `orbel version new` writes `app.Versions(2)` in `bootstrap/app.go`, in place of a copy of the domains, and
  `orbel make resource` serves its domain from version 1.
- **Breaking:** in `bootstrap/`, `orbel check` refuses the `Routes` and the `Module` of a domain, which would answer twice. The
  routes of a domain without a version are given by its function `Webhooks`.
- **Breaking:** the module is `github.com/orbelhq/go-framework/v3`.
- **Breaking:** `database.OnConflict(dialect, "id", ...)` is `dialect.OnConflict("id", ...)`.
- **Breaking:** only the dialects of the core implement `database.Dialect`, so that a new method breaks no project.
- **Breaking:** `orbel.Route` and `orbel.RouteGroup` are values: each of their methods returns a changed copy, so that two
  routes may start from the same one. `Get`, `Post` and the others return a `Route`, and `Group` a `RouteGroup`.
- **Breaking:** `app.Endpoints()` gives an `orbel.Description` of each route, with its `Method`, its whole `Path` and its
  `Version`; `Route.Describe` and `Route.Version` are gone.

## [2.11.0] - 2026-12-26

### Added

- `DB.InTurn` runs a write that the project makes on `app.DB()` itself after those that came before it, with SQLite.

### Fixed

- With SQLite, the writes run in the order in which they came, and no longer hold a connection while they wait. Under
  many writes at once, one could wait for more than a second behind those that came later, and the reads waited with them.

## [2.10.0] - 2026-12-26

### Changed

- `orbel check` holds each file of a domain to its role on the tables by the types of the code, and no longer by its imports
  alone. The service opens the tables, or a file of its own that answers no request, or `infrastructure/`:
  - The handler, the params, the response, the model, `http/` and `application/` hold neither a table, nor the storage, nor
    the `*orbel.App` that gives them, even through a field or a method of the service.
  - `routes.go`, `module.go`, `jobs.go` and `bootstrap/` only give the storage to what opens the tables, under its own type.
  - The check follows what leads to the tables, however many files and packages: only the service uses it, and another domain
    calls this service.
  - `module.go` gives an adapter to the use cases, never to `http/`, and calls none of its methods. `http/` uses no port.
  - A library that reaches a database, such as gorm, sqlx or pgx, has no place where the tables have none. `bootstrap/` still
    imports its driver as `_`.
- `orbel check` refuses the import of a domain under the name `.`, and reports a package that does not compile.

### Fixed

- Two `orbel make migration` at once, or two calls of `database.NewMigration`, that choose the same file no longer overwrite
  each other: one writes it, and the other fails with an error that is `fs.ErrExist`.

## [2.9.1] - 2026-12-25

### Fixed

- On macOS, `Sessions.Rotate` with the cache files could give a session to several requests that rotate one token at once:
  `Cache.Take` now has one winner there too. Linux is not known to be affected.

## [2.9.0] - 2026-12-25

### Added

- On PostgreSQL, a migration whose first line is `-- orbel:no-transaction` runs out of a transaction, with one statement,
  such as `CREATE INDEX CONCURRENTLY`, which waits as long as it needs. Any other statement there gives up after 5 seconds
  behind a transaction that holds its table, as in the other files. MySQL and SQLite ignore that line.
- MariaDB, from 11.4, with the `mysql://` of `DATABASE_URL`: the migrations take their lock there, `DATABASE_TIMEOUT`
  stops a statement, and a row that another transaction changed meanwhile answers `503` with `Retry-After`.
- `RawRoute.Deadline`: `app.Handle("POST", "/hooks", hook).Deadline()` ends the context of a standard handler 2 seconds
  before `WRITE_TIMEOUT`, as for the other routes. Without it, nothing changes.
- `LOG_FORMAT=json` writes each line of the log as a JSON object, with its time in UTC. `text` stays the default.
- `App.ReplicaDB` gives the replica of `DATABASE_READ_URL`, for the metrics of its pool.

### Changed

- The log has a warning when the replica does not answer as the API starts; the API starts anyway. The text of an error of
  the replica begins with `the replica of DATABASE_READ_URL: `.
- On PostgreSQL and MySQL, `database.Migrate` closes the connection that it used, in place of giving it back to the pool.

## [2.8.0] - 2026-12-25

### Added

- `MAX_CONNECTIONS_PER_CLIENT` (`Config.MaxConnectionsPerClient`), optional, is the most connections that a client
  keeps open. Behind a proxy, name it in `TRUSTED_PROXIES` first: it has no limit.
- `GET /ready` adds `"database": "read_only"` to its body while the main database refuses the writes, and stays at `200`.
  A change that it sees writes a warning in the log.
- `database.DriverConn` gives the connection of the driver behind the one of `sql.Conn.Raw`. See
  [UPGRADE.md](UPGRADE.md#from-27-to-28) if your code calls `Raw`.

### Changed

- The expired sessions, idempotency keys and counters are deleted by batches of 10,000 rows, each in its own transaction.

### Fixed

- When another server becomes the main database, the API opens its connections again and writes to it without a restart.
  A write that the database refuses because it only reads answers `503` with `Retry-After`, in place of `500`.
- On MySQL, the server stops a statement when its request ends, as on PostgreSQL.
- A statement whose connection to the database breaks before its answer gives `503`, in place of `500`, without
  `Retry-After`: its change may be made.
- On PostgreSQL, a request passes after a migration that changes the type of a column that it reads.

## [2.7.0] - 2026-12-24

### Added

- `DATABASE_READ_URL` (`Config.DatabaseReadURL`), optional, names a replica of the database.
  `store.NewTable[Report](app.Storage().Replica())` reads it, for a list or a report that may miss the last changes.
  Nothing goes there by itself, the replica refuses a write, and it reads in the transaction of the request when there is
  one. Without the setting, the same code reads `DATABASE_URL`. A replica that is down answers `503` on the routes that
  read it, and leaves `GET /ready` at `200`.

## [2.6.0] - 2026-12-24

### Added

- `app.RateCounter(orbel.NewDatabaseCounter(app))` counts the requests of every `Throttle` in the database, for several
  instances of the API. Its documentation gives the migration of its table. The server does not start, and `GET /ready`
  answers `503`, while the counter given to `app.RateCounter` fails.

### Changed

- The values of the data that PostgreSQL and MySQL quote in their errors, in English, are hidden in the log, such as the
  email that another row has.
- A page past the end of a list is no longer read from the database.

### Fixed

- On MySQL, the requests that write a session or an idempotency key no longer wait while the expired ones are deleted.

## [2.5.0] - 2026-12-24

### Added

- `orbel ready`: asks `/ready` of the API of this machine, for the `HEALTHCHECK` of an image without a shell.
- `app.Handle(...).MaxBody(10 << 20)`: a standard handler reads a body of up to this number of bytes.

### Changed

- `DATABASE_TIMEOUT` (`Config.DatabaseTimeout`), 30 seconds by default, 0 for none: PostgreSQL stops a statement that runs
  for longer, MySQL a `SELECT` or the wait for a row, and the request answers `503`. A limit that `DATABASE_URL` sets wins,
  and a migration has none.
- The context of a request ends 2 seconds before `WRITE_TIMEOUT`, or at half of it when it is under 4 seconds: the client
  gets a `503` where its connection was cut. A handler of `app.Handle` keeps its context.
- On PostgreSQL and MySQL, a migration waits 5 seconds for a table that a transaction holds, then fails. A file that must
  wait longer begins with `SET LOCAL lock_timeout`, on MySQL `SET SESSION lock_wait_timeout`. On MySQL, keep one `CREATE`,
  `ALTER` or `DROP` per file: those before the one that failed stay.
- A handler of `app.Handle` reads a body of 1 MiB at most, unless it sets `MaxBody`.

### Fixed

- `?sort=` on an unknown field answers `422`, and no longer `500`.

## [2.4.0] - 2026-12-24

### Added

- `orbel db reset` erases the whole database, on SQLite, PostgreSQL and MySQL, then applies the migrations again:
  `orbel db seed` fills it afresh. It runs with `APP_ENV=local`, `development` or `testing` only, and `production` is the
  default. `database.Erase` does it in code, and `Config.IsDevelopment` tells whether `APP_ENV` is one of the three.
- `orbel make seed orders` writes `database/seeds/orders.go`, and adds it to `app.Seeds(...)` in `bootstrap/app.go`.
- `Config.Variables` holds the variables that `LoadConfig` read, where a project finds its own settings, such as the
  address of a payment service: `app.Config().Variables.Get("PAYMENTS_URL", "")`. A test sets one with `t.Setenv`. A
  text of the `Config`, or of a `config.Env`, never shows them.

### Changed

- The seeds are declared in `bootstrap/app.go`, with what every domain shares, rather than among the routes. A project
  that calls `app.Seeds(...)` in `bootstrap/routes.go` still works.

### Fixed

- `orbel.Version` is the version of the release: it still said 2.1.0 in 2.2.0 and 2.3.0.

## [2.3.0] - 2026-12-24

### Added

- `orbel.Serve(bootstrap.API)`: the whole main function of an API. It reads `.env` and the environment, builds the API and
  runs it until an interrupt or a SIGTERM. A function after it changes the configuration in code:
  `orbel.Serve(bootstrap.API, func(cfg *orbel.Config) { cfg.Logger = logger })`. A `cmd/api/main.go` that calls `LoadConfig`,
  `New` and `app.Run` itself still works.

## [2.2.0] - 2026-12-23

### Added

- `database.OnConflict(dialect, "id", "count = ?")`: the end of an `INSERT` whose row may be there already, in the words of
  each database, for the statements that a project writes itself.

### Changed

- `LoadConfig` and `New` return every mistake of the configuration in one error, a line each: they stopped at the first.
- `orbel check` no longer counts what only declares: the lines of the `orbel.Routes{...}` that a function returns, unless a
  function literal is in it, and the parameters of a constructor that returns `T{...}` with each of them in a field. One
  that returns `&T{...}`, or that takes a pointer, a function, an interface or a channel, receives dependencies, and keeps
  the limit of 3. The strict step counts the lines of a function, in place of `funlen`.
- The last value of a query key, or of a field of a form, that is sent twice counts, unless the field is a list; an empty
  one counts for nothing. A number is written as in JSON: `1e3`, but no longer `01`, `.5` nor `0x1p3`.
- `page` goes up to 1000000000, and `+1` is no page.
- An email address has a domain with a dot: `ada@localhost` is refused, and so are quotes.

### Fixed

- A tool call whose path argument is missing or wrong gets a result that the agent reads, and no longer an error of the
  protocol.
- `/health/`, `/ready/` and the other entry points answer with a slash at the end, as a route does.
- A query string that is badly encoded, such as `?q=%zz`, reaches its field: it was left out in silence.
- A date and time whose offset is out of range, such as `+24:00`, is refused.
- The `id` of a message to `/mcp` is a text or an integer, as the protocol says: a `null` one is an error, and no longer a
  notification.

### Security

- A JSON body with bytes that are not UTF-8, or with half of a character such as `"\ud800"`, answers `400`: the text was
  changed in silence.
- A path parameter never holds a backslash, which some systems read as a slash.

## [2.1.0] - 2026-12-23

What Node brought, so that the four languages answer the same way.

### Added

- `app.Checks(queue.Ping)`: what the API needs besides its database. The server does not start without it, and
  `GET /ready` answers `503`.
- `ACCESS_LOG_LEVEL` and `Config.AccessLogLevel`, `debug` unless they are set: the level of the line that each request
  writes in the log.
- The `200` of an action whose response is `Versioned`, such as `POST /orders/7/pay`, has the `ETag` of the new version:
  the client sends it in the `If-Match` of its next change, without a `GET`.
- `Accept-Patch` on `OPTIONS` and on a `405`, for a path with a `PATCH`.

### Changed

- A body whose `Content-Type` names another charset than UTF-8 answers `415`: it was read wrong, or refused as invalid
  JSON.
- An error that `app.Problems` lists twice stops the start: the second problem never answered.

### Fixed

- A short text says `Vary: Accept-Encoding` as a long one does: a cache could give the short version to every client.
- The `Allow` of `/health` and `/ready` names `OPTIONS`, which they answer, and the `Accept-Patch` of a route that takes
  files names `multipart/form-data`.
- `/docs` without a route names `orbel make resource`: it sent to `routes/v1.go`, which a new project does not have.

## [2.0.0] - 2026-12-23

An application is written another way, simpler, and the same one in every language of Orbel. [UPGRADE.md](UPGRADE.md)
gives the replacement of each name, setting and command. Its candidates, `2.0.0-rc.1` and `2.0.0-rc.2`, have their notes
on their releases.

### Added

- A route is a value: `orbel.Get("/users/{id:int}", handler.Show)`, and a domain gives the list of its own,
  `orbel.Routes`. A group writes a guard once: `orbel.Group("/admin").RequireSession().Routes(...)`.
- An input is one struct whose tags say where each field comes from: `path:"id"`, `query:"sort"`, `json:"email"`. The
  rules hold at any depth, in a list or a map of structs, and an error names the path of its field, `lines.0.quantity`.
- `orbel.Created[T]` answers `201` with its `Location`, `orbel.Response[T]` chooses a status and headers, and both keep
  the type of their body in the OpenAPI document.
- `Table.Change` applies a rule of the model to the row that it holds, so of two requests at once, the second gets what
  the first stored. `Storage.Transaction` holds the writes of several tables. `store:"unique"` names the field of a
  taken value.
- `domain.Refused`, `domain.NotFound` and `domain.Taken`: a business rule refuses without naming HTTP. The client reads
  the message in a `409`, a `404` or a `422` problem document, from a route and from an MCP tool.
- `GET /ready` answers `503` while the database does not answer.
- `app.Routes(webhooks.Routes(app))`: routes without a version, such as `/webhooks/stripe`.
- A database that is down, has too many connections, or gave up on a lock or a deadlock answers `503` with
  `Retry-After`, where it answered `500`. A connection that broke before the answer also gives `503`, without
  `Retry-After`: the change may be made already.
- `orbel routes --json` tells whether a route is a tool, `tool`, and gives the JSON Schema of what it takes, `input`.
- `Sessions.EndAll(ctx, account)` ends every session of an account, for example when its password changes.
  **Breaking:** a session names its account, `sessions.Start(ctx, strconv.Itoa(user.ID), data)`, and lasts 400 days at
  most. `Session.Account()` gives it.
- `orbel.NewDatabaseSessions(app)` keeps the sessions in the database, for several instances of the API.
- `App.Uploads()`, the files that the clients sent: `Store`, `Locate`, which gives the file of a stored path, to send
  it, and `Delete`. **Breaking:** it replaces `App.Upload`.
- `/mcp` and `orbel mcp` speak the version 2026-07-28 of the Model Context Protocol, and still those before it. On
  `/mcp`, an error of the protocol has the HTTP status of the specification, no longer always `200`.
- A write answers the `ETag` that a `GET` of the resource gives, on a `201`, a `PUT` and a `PATCH`. A response that is
  `orbel.Versioned` names the version of its model instead, and `orbel.VersionPrecondition` checks `If-Match` against it,
  by the strong comparison.
- `Route.RequirePrecondition()` answers `428` to a request without `If-Match`. `Route.Header()` describes a header of the
  success in the OpenAPI document, which now has `If-Match`, `412`, `428`, `ETag` and `Location` by itself.
- `app.Problems(orbel.ProblemOf[*domain.ClosedError](409))` answers the errors of a domain that imports nothing of Orbel,
  and `WithType` gives them a `type` and a `title` (RFC 9457), as `problem.Error.WithType` does to a problem.
  `orbel.ProblemIs(domain.ErrClosed, 409)` answers one error, even wrapped with `%w`, whose message alone is shown.
  `ProblemOf[error]`, which would show every internal error, stops the start.
- `orbel make migration idempotency` writes the table that the Idempotent routes need, for the database of the project.
  Without it, the API does not start: `GET /ready` answered `200` and each request `500`.
- `orbel.IfMatchVersion[int](r)` gives the version of `If-Match` to a use case that compares it itself, and refuses with
  an error of its own domain.
- `Route.Cache(time.Hour)` lets a client use the answer of a `GET` without asking again; the answer to a signed-in request
  stays private. `orbel.Accepted[T]` answers `202`, with a `Location` and a `Retry-After`, and `Created` takes a
  `Location` that is not under the path of the request.
- `app.Handle("GET", "/metrics", handler)` mounts a standard `http.Handler` inside the middlewares and the graceful stop
  of the API: metrics, `pprof`, or a webhook that signs the bytes of its body.
- `Config.Timeouts` sets the four timeouts of the server and the time that the requests in flight get when it stops, also
  read from `READ_HEADER_TIMEOUT`, `READ_TIMEOUT`, `WRITE_TIMEOUT`, `IDLE_TIMEOUT` and `SHUTDOWN_TIMEOUT`, in seconds. The
  defaults stay. The log has a line `shutting down` when the server starts to stop.
- A problem document has its `instance`, `urn:orbel:request:<id>`, the `request_id` of the log.
- **Experimental:** `Route.Idempotent()` runs a `POST` or a `PATCH` once per `Idempotency-Key`, whose answer is kept in the
  transaction of its writes for `IDEMPOTENCY_LIFETIME` seconds, a day by default. A missing key answers `400`, a request
  that still runs `409`, whose `Retry-After` is what is left of its lease, a key that came with another request `422`; a
  `5xx` is never kept. An answer sent again says `Idempotent-Replayed: true`. `orbel.WithActor` tells the clients apart
  when they do not use the sessions of Orbel.
- `orbel cache prune` and `app.Prune(ctx)` delete the expired entries of the cache and the expired idempotency keys. A
  running API does it every hour.
- `app.DeprecationLink(1, "https://...")` links the page that explains the end of a version (RFC 9745, RFC 8594).
- The lines of the log carry the `trace_id` of a valid `traceparent` (W3C Trace Context), beside their `request_id`.
- `store.NewKeyedTable[Order, string](storage)` stores the `id` that a domain gives, a UUID or a ULID.
- A rich domain may be written in the layers `domain`, `application`, `infrastructure` and `http`, bound by its
  `module.go`: `orbel check` holds each one to its role, and `domain` to what computes. It also refuses a service, a
  handler or a use case that changes one of its fields, which the requests share.
- `CACHE_PATH`, `UPLOAD_PATH`, `APP_NAME` and `APP_VERSION` in `.env`.
- `orbel make resource` takes the types `email`, `url`, `uuid`, `date` and `datetime`, and writes the migration of the
  table with the domain.
- `orbel check` holds each file of a domain to its role (rule `roles`): storage in the service, HTTP in the handler, and
  another domain through its service. Out of its domain, `RoutesV2` or `ResponseV2` follows
  the rule of `Routes` or `Response`.

### Changed

- **Breaking:** the module is `github.com/orbelhq/go-framework/v2`.
- **Breaking:** `orbel.New(cfg, bootstrap.API)` takes the declaration of the API, `func API(app *orbel.App)`, and returns
  every mistake of the declaration in one error, where a wrong route panicked.
- **Breaking:** a domain is a flat folder with a file per role. The façade is gone, and the layers are a choice.
- **Breaking:** `bootstrap/` declares the whole API: `app.go` what every domain shares, such as the middlewares and the
  limit of each client, then `routes.go` the domains of each version and the seeds.
- **Breaking:** a write whose route does not say `.Precondition()` answers `412` to an `If-Match`, which it ignored.
- **Breaking:** `Throttle` sends `RateLimit` and `RateLimit-Policy` as the current draft of the IETF writes them, no
  longer `RateLimit-Limit`, `RateLimit-Remaining` and `RateLimit-Reset`. Two limits are listed side by side.
- **Breaking:** a body in `application/merge-patch+json` or `application/json-patch+json`, which was read as plain JSON,
  answers `415`, and a body with a `Content-Encoding` too. A `PATCH` refused names its type in `Accept-Patch`.
- A `401` without a challenge says `WWW-Authenticate: Bearer`, and a `405` without `Allow` is a `500`: the code forgot it.
- The `ETag` that a handler gives in its `Response` stays.
- A write that declares `.Precondition()` and whose handler never compares an `If-Match` that was sent answers a logged
  `500`: it answered `200`, as if the version had been checked. What the handler already wrote stays, unless the route is
  Idempotent: the test of the route finds the mistake.
- `orbel migrate` and `orbel migrate status` read the settings alone, and run before the API can start.
- **Breaking:** `orbel check` holds the folders under a layer to the role of the layer, `domain/values` to that of
  `domain`, and refuses a package with those under it: `net`, `os` and all of Orbel in a use case, `problem` in a service
  or in the infrastructure, `database/sql/driver` in a model. A layer imports no other folder of its domain.
- **Breaking:** SQLite is the default storage, in `storage/database.sqlite`.
- **Breaking:** an integer of a path says so, `{id:int}`; `{id}` is a text and `{key:uuid}` a UUID.
- **Breaking:** `If-Match` is checked by the table on the row it holds, with `orbel.Precondition`, on a route that
  says `.Precondition()`.
- **Breaking:** a taken value answers `422` with its field, no longer `409`.
- **Breaking:** a middleware of `app.Use` runs once for a message of `POST /mcp`. Those of a group and of a route run
  for each tool call.
- **Breaking:** `App.Routes()` is `App.Endpoints()`, and `Route.Describe()` gives `IsTool` and `Input` in place of
  `Rules`.
- **Breaking:** `orbel make` and `orbel version` answer `{"files": [...], "next": "..."}` with `--json`; the version of a
  route without one, and the date of a migration that is pending, are `null`. `Migration.AppliedAt` is a `*string`.
- **Breaking:** `app.SessionStore(store)`, in the declaration of the API, replaces `Config.SessionStore`. The `Delete`
  of a store tells whether the key was there, so `SessionTaker` is gone.
- `orbeltest` tests on the engine of `DATABASE_URL`, read from the environment or `.env`: on PostgreSQL and MySQL, in
  `app_test` beside `app`, which the project creates once.
- The server of `/mcp` has the name and the version of the API, `APP_NAME` and `APP_VERSION`, no longer those of Orbel.
- `MaxBody` also holds for a form with files, whose `413` gives its limit in bytes.
- The limits of the code are 5 paths, 12 statements, 20 lines, 2 levels of nesting and 3 parameters, constructors
  included: they were 3, 8, 20, 1 and 2 or 4.
- The flags of a command are written `--json`, anywhere among its arguments.
- `orbel make api` tells what it created, updated, skipped and refused, and exits `1` when it refused a path.
- **Breaking:** `orbel check` refuses a Go package out of `bootstrap/`, `bootstrap/middleware/`, `cmd/`, `database/`,
  `internal/` and `tests/`: a folder such as `config/` or `routes/`, or a file at the root of the project.
- **Breaking:** `orbel check` holds `bootstrap/middleware/`, the technical middlewares of the project, to the role of
  `bootstrap/`: no storage, and nothing of a domain but its routes or its module.

### Removed

- **Breaking:** the storage in JSON files, `Router`, `Request.ID`, `Request.Int`, `Request.Location`,
  `Request.CheckPrecondition`, `Config.WriteLocker`, the rules `unique` and `exists`, `STORAGE_DRIVER`, and the routes
  files per version.

### Fixed

- A client that leaves before its answer is no longer an error of the server: the line is at the debug level, and the
  access log shows `499`, where it counted a `500`. A panic is still an error.
- `POST /health` and `POST /ready` answer `405` with `Allow: GET, HEAD`, where they answered `404`.
- `store.NewTable` of a struct that is no model is an error of `orbel.New`, where the program panicked.
- The answer to a `HEAD` has the `Content-Length` of the `GET`.
- An empty text in a body, JSON or a form, is a value, that every rule of its field checks: `PATCH {"email": ""}` answers `422`, where it
  stored the empty text whatever the rules. Only `null`, when the field takes it, and a field left out skip them. In a
  query string, `?name=` is still no value. `orbel make api` gives `min=1` to a required text without a `minLength`, and
  the test that `orbel make resource` writes tries an empty text.
- The packages of a project test at once on MySQL: some failed with `Unknown database`, while another one emptied the
  database of the tests.
- Several processes that open a new SQLite file together no longer fail with `database is locked`.
- A field with two tags, such as `query` and `json`, is always read from the path first, then the query, then the body.
- `Accept-Version` never changes the path of a route that exists as it was sent.

## [1.2.0] - 2026-12-23

### Added

- `App.Version` takes the routes of several domains: `app.Version(1, users.Routes, products.Routes)`. Each function has
  a router of its own, whose `Use` holds for its routes only. `app.Version(1, routes.V1)` works as before.
- `DATABASE_MAX_CONNECTIONS` (`Config.DatabaseMaxConnections`), 25 by default: each process of the API keeps at most
  that many connections open to its database. A request waits for a free one until it ends, which may be when its
  client leaves; the number times the processes must stay under the `max_connections` of the server. Each connection
  is renewed after 30 minutes, or after 5 minutes unused.
- Package `failure`, the errors of a business rule, which know nothing of HTTP: `failure.Refused("The user is already
  deactivated.")` returned by a model answers `409` with that message as the detail, and `failure.NotFound("No user
  has this email.")` answers `404`. Wrapped with `%w`, they answer the same, and the wrapping text never reaches the
  client, nor that of a tool call of `POST /mcp`. A `*problem.Error` in the chain wins; any other error stays a `500`.
- The OpenAPI document lists `409` on every route that writes: a business rule or a stored row can refuse it.
- `Storage.Transaction(ctx, work)` runs `work` in one transaction: every call of a table, of `Exists` and of `Unique`
  made with the `ctx` it receives is part of it, which commits when `work` returns nil and rolls back on an error or a
  panic. `Table.Lock(ctx, id)` reads a model and keeps it until the transaction ends, so that a rule such as "the
  stock never goes below zero" holds under concurrent requests: `SELECT ... FOR UPDATE` on PostgreSQL and MySQL; on
  SQLite and on JSON tables, the transaction holds the database or the storage from its start. `Storage.SQLTx(ctx)`
  gives the `*sql.Tx` for raw SQL in the same transaction. A JSON transaction writes each changed file at its commit,
  all of them or none when one would pass 8 MiB. Inside `work`, use its `ctx` only: a call with another one waits for
  the end of the transaction, and never returns on JSON storage. After a call that failed, `work` returns its error:
  PostgreSQL refuses the rest of the transaction.

### Changed

- `routes/api.go` is the only file of routes of a new project: a list for each version, `v1`, with a line per domain,
  `users.Routes`. `orbel make resource` and `orbel make api` write the endpoints of a domain in its interface layer,
  `internal/products/interfaces/routes.go`, and add `products.Routes` to the list; `orbel version new` copies the list
  of the last version. A project with `routes/v1.go` keeps it: they add `products.Routes` there.
- The `routes` field of `orbel make resource -json` is `products.Routes`, where 1.1 wrote `productRoutes`.
- `orbel check` lets the façade of a domain, `internal/products/products.go`, import `orbel`, which its `Routes`
  function needs. `net/http` stays refused there.
- `orbel make resource` and `orbel make api` write the test of a domain in `tests/feature/`, in a package of
  its own, `tests/feature/products/products_test.go`, where it calls the API through the façade of the domain:
  `products.CreateParams` and `products.Response`. They refuse a domain whose test exists before they write anything.
- `orbel check` keeps the storage of a domain in its `infrastructure` layer (rule `layers`): the three other layers
  never import `database/sql` or `database`, nor build a table with `store.NewTable`, and `domain` never imports
  `store`. Tests are free, and the façade is not checked.
- `orbel check` refuses the `problem` package in the `application`, `domain` and `infrastructure` layers of a domain
  (rule `layers`): HTTP errors belong to its interface layer. A 1.1 project that returns `problem.New` from those
  layers fails the check; return `failure.Refused("…")` in place of a `409` and `failure.NotFound("…")` in place of a
  `404`, which answer the same. For another status, return a plain or a `failure` error, and build the
  `problem.New(status, …)` in the handler of `interfaces`.
- SQLite enforces the foreign keys of a database opened by `database.Open`, as PostgreSQL and MySQL do: deleting a row
  that another row needs answers `409`. `sqlite:shop.sqlite?_pragma=foreign_keys(0)` turns them off.
- `database.Migrate` runs on one connection of the database. On SQLite with the foreign keys on, they are off while the
  files run, so that a file can rebuild a table as SQLite documents it, without deleting the child rows through `ON
  DELETE CASCADE`; `ON DELETE` and `ON UPDATE` actions do not run in a migration file either. A file after which more
  rows have no parent row than before it fails, names the first such rows of the database, which may be older than the
  file, and is rolled back. The check counts those rows: it misses a file that repairs one row and breaks another, a
  `REFERENCES` left to a dropped table that has no child row, and a row that another connection repairs while a file
  runs. The keys are on again when the run ends, or the connection is closed.
- `orbel make migration` writes in the new file how each database writes the `id` column of a table, and that MySQL
  ignores a `REFERENCES` written on a column.
- A SQLite transaction takes the write lock as it begins (`_txlock=immediate`, unless `DATABASE_URL` sets
  `_txlock`): one that read, then wrote, failed at once on the lock of another writer.
- `Seeder.Table` inserts its rows in one transaction: all of them, or none when one fails, and a JSON table is written
  once, where 1.1 wrote its file for each row and kept the rows before the one that failed.
- `Seeder.Table` checks each field of a row whose `validate` tag holds `unique=<table>` before it inserts the row, as
  the rule checks a request: a value that another row holds is `ErrConflict`, which names the column and the value.
  A seed run twice now fails on JSON storage as it does on a SQL table with a `UNIQUE` constraint, and leaves the
  table as it was; 1.1 inserted the same values again on JSON storage.

### Fixed

- The OpenAPI document gives the status that a route answers: `204` for `None`, `200` for a value and `201` for a `POST`
  that returns `Created`. It said `201` for every `POST` and `204` for every `DELETE`.
- An input with `validate` tags inside a list or a map of structs stops the API when it starts: nothing checked them, and
  a wrong value reached the handler.
- An API no longer opens a connection per request under load until PostgreSQL or MySQL refuses them: the pool that
  `New` opens for any `DATABASE_URL` had no limit. `database.Open` alone keeps the pool of `database/sql`.
- `New` stops with an error when the database does not answer within 10 seconds, where it could wait without end.
- A value stored in the cache for a negative time, such as the time left until a past date, has expired. It was kept
  forever.
- `min` and `max` on an object count its entries, as the OpenAPI document said. They were not checked.
- A `_pragma` in a SQLite `DATABASE_URL` no longer drops the wait of 5 seconds for the lock of another writer.
- Two `orbel migrate` at once, such as two instances that migrate as they start, apply each file once. The second
  could run a file again, and fail on the table that the first created. On MySQL, a run holds a lock of the database,
  `GET_LOCK`, from the moment it reads which files are pending until its last file; on PostgreSQL and SQLite, it
  records a file before running it, in the same transaction, and the other run waits on that row, then skips the file.
  A file that deletes its own row from `migrations` fails on PostgreSQL and SQLite, as one that drops the table did.
- `/docs` without a route names `orbel make resource`: it sent to `routes/v1.go`, which a new project does not have.

## [1.1.1] - 2026-12-23

### Fixed

- An empty text in a body is a value, that every rule of its field checks: `PATCH {"email": ""}` answers `422`, where it
  stored the empty text whatever the rules. Only `null`, when the field takes it, and a field left out skip them. In a
  query string, `?name=` is still no value. `orbel make resource` and `orbel make api` give `min=1` to a required text in
  `UpdateParams`: add it to the ones that your project has already, for `{"name": ""}` to be refused too.

## [1.1.0] - 2026-12-22

### Added

- `APP_HOSTS` (`Config.Hosts`), such as `api.example.com,10.0.0.2`: a request to another host answers `421`, except
  `GET /health` and the requests to localhost. Unset, a request to any host is served out of debug. A `Host` header
  given to `orbeltest` is the host of the request, `localhost` by default.
- A record that your code logs with the context of the request, `logger.InfoContext(r.Context(), ...)`, carries its
  `request_id`, as those of Orbel do: the `X-Request-Id` of a response finds all its lines. A `Config.Logger` of your
  own gets it too.
- `orbel check` checks the layers of the domains (`internal/strictlint`, rule `layers`). In `internal/<domain>/`,
  `interfaces` never imports `infrastructure`, `application` never imports `interfaces`, `infrastructure` imports
  neither of them and `domain` no other layer; any other package imports the façade `internal/<domain>` only. A
  project whose folders do not have these names sees no change.
- `SessionTaker` is a `SessionStore` with `Take(ctx, key)`, which removes a key and tells whether it was there, such as
  the `DEL` of Redis. `cache.Cache` has it.
- `Config.WriteLocker` holds the locks of the writes that carry `If-Match` or `If-None-Match`, such as the advisory
  locks of PostgreSQL: with a `WriteLocker` on a store that the instances of the API share, two writes sent at once
  with the same `ETag` never both pass, on whichever instances. Without it, the locks are in the memory of each one.

### Changed

- The `routes` field of `orbel make resource -json` is the name of the function of the routes, `productRoutes`, which
  the version lists or calls, instead of its call, `productRoutes(r, app)`.
- `orbel make resource` and `orbel make api` write a domain with its façade `internal/products/products.go` and four
  layers: `interfaces` (handlers, response, HTTP tests), `application` (service, params), `domain` (model) and
  `infrastructure` (table). The existing domains of a project keep working as they are.
- They write the function of the routes, `productRoutes`, in `routes/<package>.go` (`routes/orderitems.go`, where 1.0
  wrote `routes/order_items.go`, whose name could end in `_test` or `_linux`), and add it to the list `v<N>Routes` of
  the version, which `V<N>` runs: a version of 50 domains stays within the limits of `orbel check`. A new version of
  `make api` gets the list, and `version new` copies and renames it. A version without the list gets the call at the end
  of `V<N>`, as before. `make resource` and `make api` refuse a domain whose `routes/<package>.go` exists, before they
  write anything, and `make resource` a model named as a version, `V2`.
- `orbel version new` writes the function of the new version and its list alone: it calls the functions of the
  domains, in their files, until it breaks one.
- A JSON body has 128 KiB at most, 1 MB before: `413` beyond. A route that takes more says so with
  `Route.MaxBody(1 << 20)`. A body or a message of `/mcp` that nests more than 32 arrays or objects answers `400`.
- `APP_DEBUG` counts only when `APP_ENV` is `local`, `development` or `testing`; any other value ignores it, as
  `production` did.
- In debug, the API answers localhost and the hosts of `APP_HOSTS` only, whatever its address: a phone of your network
  or another container needs its host in `APP_HOSTS`. The warning of a debug API on every network is gone.
- `/mcp` takes the messages of a browser from localhost and the hosts of `APP_HOSTS` only: a page of your public API
  that calls it needs the host of the API there. An agent sends no `Origin` and is not concerned.
- Beyond 100,000 clients in a window, the memory counter of `Throttle` counts a new client with those of its network,
  `/16` in IPv4 and `/48` in IPv6, where every new client shared one count.
- `/mcp` tells the agent that the results of the tools are data, never instructions, and marks each tool of another
  method than `GET` as destructive (`destructiveHint`).
- A JSON table takes 8 MiB at most: a create or an update beyond is `store.ErrFull`, which answers `507` and logs the
  file to move to a database with `STORAGE_DRIVER=database`. Reads and deletes still work.
- A comment after a value of `.env` is no longer part of it: `APP_ENV=local # my computer` is `local`. A `#` counts only
  after a space and out of quotes: put quotes around a value that holds one, `"a # b"`.
- `Config` prints `[hidden]` for `DatabaseURL` with `fmt` and `log/slog`, so that a log never holds its password.

### Security

- The middlewares of `app.Use` read the path that the router matches: `/v1/users` for `/users` with
  `Accept-Version: 1`, and for `/v1/users/`. Before, they read the path as sent, so one that guards a path let these
  requests through. A handler and the log of an error read that path too; the line of a request in the log keeps the
  path as sent. A guard on a route or on a group was not affected.
- `/mcp/` answers as `/mcp`, with or without `Accept-Version`.

### Fixed

- The façade that `orbel make resource` writes gives `CreateParams` and `UpdateParams`, which another domain needs to
  call the `Service` without importing its application layer.
- The rules of `orbel check` keep HTTP out of the application, domain and infrastructure layers of a domain, the
  folders that `orbel make resource` writes, and out of their subfolders. They guarded `internal/<domain>/*.go` only,
  the layout of 1.0, which stays guarded.
- A nil value in the filter of `Paginate` or `First`, such as a nil `ParentID *int`, finds the rows without a value on
  a SQL table too (`IS NULL`): it found them on a JSON table, and none in a database.
- Rows of the same value in a descending sort, `store.SortBy("-name")`, follow their ids on a JSON table too, as on a SQL
  table: it reversed them.
- `orbel make api` and `orbel make resource` make every change of a domain before they write one: a version that
  cannot take the domain, or a `routes/<package>.go` that exists, even as a link, leaves the project as it was. They
  wrote the line of a new version in `routes/api.go`, and the domains before it, then stopped.
- `orbel version new` leaves no `routes/v<N+1>.go` behind when `routes/api.go` has no `app.Version` line.
- An array field of an input read from the query string or a multipart form takes each value of its repeated key,
  cast to the type of its elements, text, a signed integer, a float or a boolean: `?tags=a&tags=b` gives
  `["a", "b"]`, `?ids=1&ids=2` gives `[1, 2]` to an `[]int`, `?tags=` the empty array. It answered `422` whatever
  was sent. An element of the wrong type answers `422`; a number that is not finite, such as `NaN`, is not a number.
  The JSON Schema of an array, in the OpenAPI document and the MCP tools, gives the type of its elements in `items`.
- An array argument of a GET tool is one value of the query string per element, without its `null` or empty
  elements, and a `null` argument is left out: it was sent as JSON text, which the route refused. A tool call no
  longer takes the `If-Match`, `If-None-Match`, `If-Modified-Since`, `If-Unmodified-Since`, `If-Range`, `Range`,
  `Accept`, `Content-Encoding` and `Content-Length` of the `/mcp` request: a GET tool answered an empty `304`, a
  write that checks its precondition `412`.
- `Run` cancels the requests that are left when they outlast the 10 seconds of a shutdown, or when the server fails,
  closes their connections and waits until their handlers return before it closes the database: the handlers went on
  while the database was closed under them.
- A header of a `Response` replaces the header of the same name that the API or a middleware set, except `Vary`,
  `Set-Cookie`, `Link` and `Access-Control-Expose-Headers`, which list values and get its values too: the response
  sent both values, `Cache-Control: no-cache, max-age=60` or two `Access-Control-Allow-Origin`. A header without a
  value changes nothing. Its `Cache-Control` keeps the `no-store` and the `private` that the API or a middleware set,
  as lines before its own, so that a signed-in response stays private; a qualified `private="X"` does not count. A
  problem follows the same rules. A response that sets a cookie, or whose middleware does, is `no-store`. The `ETag`
  stays the one of the body, and the `Content-Type` of the response decides its gzip. A `304` carries the headers of
  the response, as the `200` would, without `Content-Type` or `Content-Language` (RFC 9110 §15.4.5): it lost them.
- `orbel check` runs golangci-lint with the rules of the framework, given on its standard input, and no longer reads
  the `.golangci.yml` of the project: a limit, a linter or an option changed there (a decoy key, `depguard`,
  `forbidigo` or `gosec` removed, `new-from-rev`, `tests: false`) let code over the limits pass. The file of the
  project serves editors only and may be missing.
- The strict step refuses a generated file, which the linters skip: a `// Code generated ... DO NOT EDIT.` line
  anywhere in it, or a first comment that says `DO NOT EDIT`. It refuses a file that the build of the platform leaves
  out (`//go:build production`, `_darwin.go` on Linux), which no step checked while a build with its tags compiles
  it, and a build constraint on a version of Go (`//go:build go1.21`), which checks the file as that older Go.
- The strict step refuses the code that the build compiles and no step checks: a package that the build uses and
  `./...` does not match (under `testdata/`, `./vendor/` or a folder starting with `.` or `_`, an `ignore` of
  `go.mod`, a module replaced by a folder, another module of a workspace), whatever is not the standard library or in
  the module cache; a `main` package whose folder `./...` does not match (the same folders, or a module of its own
  below the project), which a Dockerfile could build; a file that `go test -race` leaves out (`//go:build !race`);
  code in C, C++, Objective-C, Fortran, SWIG or assembly, and `.syso` objects, in a file that imports `"C"` or in a
  file of a package that the go command compiles.
- The strict step refuses the directives that the linters obey and it did not see: `// nolint` with spaces or more
  slashes, `//gosec:disable`, `//gocognit:ignore`, and the `//line` and `/*line` directives, which hid findings of
  revive; it reports a finding where the file has it, whatever a line directive says. gosec ignores its own
  directives.
- Writes sent at once with the same `If-Match` all passed `r.CheckPrecondition` when they read the resource before
  any of them changed it: ten `PATCH` could answer two or three `200`. A `PUT`, `PATCH`, `DELETE` or `POST` that
  carries `If-Match` or `If-None-Match` now runs its handler alone among those of its resource, whatever its version
  and however its ids are written, so that one passes and the others answer `412`. A write without these headers, a
  write through another path and a write of another instance of the API are not serialised with it; a resource that
  the path does not name, such as `/me`, has one lock for all its clients. A request whose client leaves while it
  waits is not served: its handler is not called, and its context error is logged as a 500.
- `Sessions.Rotate` gives one new session for a token: of the requests that rotate it at once, one gets the session and
  the others a `401`, where each got a session of its own. Among several instances, this holds when their
  `Config.SessionStore` is a `SessionTaker`; otherwise it holds within each instance.
- A text of the input that is not UTF-8 or that holds a NUL character, which PostgreSQL refuses to store and so
  answered 500, is refused: 422 for a text of the body, the query or a form, a text inside a list or an object, keys
  included, and the name of an uploaded file; 404 for a text path parameter, which matches no route, and an invalid
  argument for an MCP tool. Invalid UTF-8 in a JSON body is not refused: the JSON decoder reads it as U+FFFD.
- A JSON table refuses a create or an update of a value that another row holds in a column that a `unique` rule
  checks: two requests at once both passed the rule, and both rows were stored. The later write is
  `store.ErrConflict` (409), as with a UNIQUE index of SQL. A column is known from the first check of its rule in the
  process, so a write made before it, such as a seed, is not refused; nil and "" are never taken on a write, and the
  value of a deleted row is free again.
- A table keeps a whole number that an int cannot hold, such as a `uint64` beyond the largest int or a `*big.Int`,
  with its exact digits: it was written as a float64, so 18446744073709551615 became 18446744073709552000, or 2^63 + 1
  became 2^63 in a MySQL BIGINT UNSIGNED. A JSON table finds, filters and sorts it exactly. A SQL table writes its
  digits, which a NUMERIC column, a MySQL BIGINT UNSIGNED or a TEXT column of SQLite or MySQL keeps; a signed BIGINT
  of PostgreSQL, or of MySQL in strict mode, refuses it with an error instead of a wrong value. SQLite keeps no integer
  beyond int64: an INTEGER or NUMERIC column rounds it to a REAL, silently for most values, so store it in a TEXT
  column there. A float64 field of a whole value beyond an int is kept as the digits of its shortest form, such as
  9223372036854776000 for 2^63, which a filter matches with a float64 and not with the exact integer.
- `store.Page.Meta` of a page without a size, such as `store.Page[T]{}` built by hand, gives a last page of 1
  instead of panicking on a division by zero, which answered 500.
- A `Throttle` declared again with the same name and limits, as in the routes of a domain that two versions share
  after `orbel version new`, is the same Throttle, with one count per client, instead of a panic at start. A name
  declared again with other limits still panics. A request that runs more than once through the same Throttle, on
  its route and on its version or group, is counted once.
- A table reads the text of a number into a number field: a DECIMAL or NUMERIC column, which the drivers of
  PostgreSQL and MySQL give as text, a SQLite TEXT, or a string of a JSON table. It answered 500 "a row does not
  fit", after the row was written. A number field tagged `,string`, or whose type has its own `UnmarshalJSON` or
  `UnmarshalText`, still gets the text, and so does now a type with `UnmarshalText` only, such as `*big.Float`. A
  decimal into an integer field, such as 3.00 into an int, and NaN still fail.
- A delete that a foreign key refuses is `store.ErrConflict` (409), as a create or an update that a constraint
  refuses, instead of 500. On SQLite a foreign key is enforced only when `DATABASE_URL` sets
  `_pragma=foreign_keys(1)`, with `_pragma=busy_timeout(5000)` too: a URL with a pragma does not get the default one.
- A middleware that panics when its chain is built, at the first request, panics again at each request, which
  answers 500: the requests after the first one no longer skip the middlewares outside it, such as a guard of
  `app.Use` or of `Route.Use`. After such a failure, `app.Use`, `Route.Use` and the declaration of a route or a
  version panic, as they do after the first request.
- A JSON table keeps an integer beyond 2^53 exactly, up to the largest int, and finds and sorts it exactly: it read
  every number as a float64, so 2^53 + 1 came back as 2^53 and the largest int could not be read. The `unique`
  rule compares it exactly too. A boolean field reads 1 and 0 of a JSON table as true and false, as of a SQL one.
- The files that the commands write in the project (`make api`, `make resource`, `make migration`, `version new`,
  `ai install`, `openapi -output`) are created with the modes 0666 and 0777 less the umask, as an editor creates
  them, instead of 0600 and 0750 that hid them from the other users of the machine and from a container that runs
  as another user.
  `database.NewMigration` creates its file and folders the same way.
- A `DATABASE_URL` that is not a URL, such as one whose password holds a `%`, no longer shows its password in the
  error that stops the start.
- Every error of 500 or more is logged: a `problem.New(503, "...")` without a cause was not.
- A `Throttle` of `app.Use` counts a tool call of `POST /mcp` once: the call runs through the middlewares of
  `app.Use` again, in the context of the `/mcp` request that the Throttle already counted. A Throttle on the route
  of the tool still counts each call.
- The build stops on a 32-bit platform (386, arm…), which Orbel never supported, instead of truncating an id or an
  integer of a table past 2^31: a table keeps the integers of the database as an int of 64 bits.

## [1.0.0] - 2026-12-21

The first stable version: from now on, a minor release never breaks code that compiles against an earlier 1.x, and
1.x gets bug fixes until 2028-06-21 and security fixes until 2028-12-21. Nothing changes from 0.12 except what is
listed below.

### Changed

- `1.x` is the default branch, `main` prepares 2.0; 0.x is no longer supported.

## [0.12.0] - 2026-12-21

### Changed

- **Breaking:** `orbel make resource` and `orbel make api` write the two layers of a domain: the application layer
  in `internal/products` (the model, its params and `Service`, the façade every other package goes through) and
  the interface layer in `internal/products/productsapi` (the handlers, the `Response` and the HTTP test), which
  reaches the products through `products.Service` only. The generated code meets the limits of AGENTS.md.
- **Breaking:** `orbel.CORS` takes at least one origin: `orbel.CORS("*")` allows any origin, as `orbel.CORS()` did.
  The choice to open the API to every site is written in the code.
- **Breaking:** `r.ID()` panics on a route without `{id}`, where it gave 0: read another parameter with `r.Int`.
- **Breaking:** `Route.Use`, `app.Version` and a route declared after the API served its first request panic, as
  `app.Use` did: the middleware would never run, and the route would change the routes while requests read them.
- **Breaking:** `problem.Newf` is removed: a constructor takes 2 parameters at most. Use `problem.New` with
  `fmt.Sprintf`.
- **Breaking:** the package `data` is `store`, `data.Store[T]` is `store.Table[T]` (`store.NewTable[T]`),
  `Page.Items` is `Page.Entries` and `orbel.Response.Data` is `orbel.Response.Body`: vague names are refused by
  `internal/strictlint`. A test generated by `make resource` decodes `{"data": ...}` into a field `Body`.

### Added

- `orbel check` runs a `strict` step after `lint`: blocks nested once at most (range loops and function literals
  included), constructors of 2 parameters at most and no vague name (`data`, `item`, `temp`, `helper`, ...), the
  rules of AGENTS.md that golangci-lint does not have. Each finding is a line `file:line:column: message (rule)`.
  It also fails on a linter directive in a Go file (`//nolint`, `//lint:ignore`, `revive:disable`, the nosec
  marker), and on a `.golangci.yml` that is missing, holds an exclusion or a `disable` key, or misses one of the
  linters or limits of AGENTS.md.
- The `dupl` threshold is 150 tokens, the default of golangci-lint, in place of 100: two route files of the same
  shape, as `make resource` writes them, are declarations and not copied logic. `scripts/guard.sh` and
  `orbel check` refuse any other value.

- `make check` runs every verification of the core, the same as CI: style, vet, guard, lint, modern forms, known
  vulnerabilities, race-detected tests and coverage. `make hooks` installs a pre-commit and a pre-push hook.
- The limits of AGENTS.md are blocking: cyclomatic complexity 3, 8 statements and 20 lines per function, tests
  included (golangci-lint), and blocks nested once, constructors of 2 parameters and no vague name
  (`internal/strictlint`). Every file of the core meets them.
- `scripts/guard.sh` refuses an exclusion or a loosened limit, and a new skipped test; `internal/strictlint`
  refuses a linter directive.
- `.github/copilot-instructions.md` and `.cursor/rules/project.mdc` point to AGENTS.md, the single source of rules.

### Fixed

- MCP `tools/list` answers an empty list, not `null`, to an agent that may call no tool, in `orbel mcp` too.
- `make resource` names the variable of a model named after a Go keyword (`Type`) `record`, not the vague `item`
  that `internal/strictlint` refuses in the project.
- A SQL table name is quoted in every statement, as its columns already were: a model whose table is a reserved
  word (`order`) works.
- `Table.First` and the `unique` rule read at most one or two rows, without `COUNT(*)` over every matching row.
- A `unique` rule leaves out the row of `{id}` only on a route whose path ends with `{id}`: `POST /users/{id}/aliases`
  no longer accepts the email of user `{id}` as free.
- Each middleware of `app.Use` is built once, at the first request, whatever the number of `Use` calls (each call
  built them all again); `app.Use` after the first request panics, as that middleware would never run.
- The memory counter of `Throttle` keeps 100,000 clients apart per window at most: beyond, new clients share one
  count, so that a flood of addresses cannot grow the memory of the process without end.
- An upload whose copy fails removes the partial file it wrote.
- Routing walks a tree of segments: O(segments) per request whatever the number of routes, without a regular
  expression on the path. A fixed segment wins over a parameter and an integer parameter over a text one, whatever
  the order of declaration (`/tags/me` was shadowed by an earlier `/tags/{slug}`); a text parameter no longer matches
  an empty segment (`/tags//posts`).
- An MCP tool call only reaches the route of its tool: a missing, empty or mismatched path argument (an id that is
  not an integer, a value with a slash) answers `-32602 Invalid arguments` instead of calling another route. The
  handler reads the path argument as it was sent (`a b`), no longer percent-encoded (`a%20b`).
- `Accept-Version` chooses a version only when it is digits, with an optional `v`: `+1` is ignored.
- The OpenAPI schema of a response comes from the Go type of the example given to `Returns`, not from its values: a
  nil pointer is the nullable type it points to, an empty slice keeps its items, a price of `10.0` is a number, a
  field omitted when empty is in the schema (and not required), `time.Time` is a `date-time`.
- A `map` field of an input is an `object` (in its schema and its check: "must be an object"), no longer an
  `array` that takes an object.
- A validate rule of another kind than the field (`validate:"integer"` on a `string`, `image` on a text) stops the
  API when it starts.
- `orbel list`, `make resource`, `make api`, `make migration`, `check`, `up`, `down`, `logs` and the `version`
  commands run without building the API: a wrong `.env` or a database that is down no longer stops them.
- `orbel version deprecate -sunset=2027-13-01` names what is wrong with the date.
- `orbel.New` and `database.Open` check that the database of `DATABASE_URL` answers: a wrong URL or a database
  that is down stops the API when it starts, instead of failing at the first request.
- An image upload that cannot be read (its temporary file is gone, the disk fails) is a logged `500`, instead of a
  `422` that says the file is not an image.
- `oneof` compares a number as it is written: `1000000` matches `oneof=1000000`, where it read `1e+06` before.
- `orbel migrate status` reports an error of the migrations table instead of a partial list with it, and
  `orbel make migration` reports a folder it cannot list instead of numbering from 1.
- `Seeder.Counts` returns a copy, and `data.Pick` of no value returns the zero value instead of panicking.
- Two tools of the same name (`GET /v1/users/{id}` and `GET /v1/users/id` are both `get_v1_users_id`), or `MCP()`
  called twice on a route, panic when declared, instead of a tool that could never be called.
- A preflight answer names `Access-Control-Request-Method` and `Access-Control-Request-Headers` in `Vary`, as it
  echoes them: a shared cache never gives it to another preflight.
- `If-Match` and `If-None-Match` are read as lists of quoted tags: a comma inside a tag, or `W/` inside its quotes,
  no longer breaks the comparison.
- A route that could never be called panics when it is declared, as `http.ServeMux` does: a parameter that is not
  `{name}` (`{id`, `{}`), a name repeated in its path, or a second route of the same method on the same paths
  (`/users/{id}` and `/users/{user_id}`). Before, the first one won in silence.
- A body that the client cuts short answers `400` instead of a logged `500`, and JSON followed by more data
  (`{} {}`) answers `400` as invalid JSON. A body over its limit closes the connection after the `413`.
- The stack of a handler that panics is logged under its own `stack` attribute, and only the panic value reaches the
  client in debug, instead of the whole stack in `detail`.
- `App.Version` panics on a version below 1 or declared twice, and `App.Deprecate` on a version not declared yet or
  a sunset before the deprecation, instead of serving a wrong or silent configuration.

- The middlewares of a route are built once, at its first request, instead of at every request: a middleware that
  keeps state from its constructor (a counter, a `sync.Once`) works.
- A response that `encoding/json` cannot encode is a logged `500` in `application/problem+json`, instead of an
  unlogged `500` served as `text/plain`; its `Location` and `Set-Cookie` are never sent.
- An `{id}` too large for an `int` (`/v1/users/99999999999999999999`) matches no route (`404`) instead of
  reaching the handler as `0`.
- `?page=0` on a route that is not paginated no longer answers `400`, and its input may have a field named `page`.
- A `PUT`, `PATCH` or `DELETE` never runs the `GET` handler of its path to check `If-Match`: that ran its side
  effects, skipped the middlewares of the `GET` route and answered from a resource the write could not see.
- `Sessions.Rotate` starts the new session before it ends the old one: a cache that fails leaves the client signed
  in with its old token, instead of signed out with none.
- `POST /mcp` reads the session once per message instead of once per tool, and a cache that fails answers `500`
  instead of hiding the tools that require a session.
- A `unique=` or `exists=` rule whose table is not snake_case (`unique=Users`) stops the API when it starts, instead
  of answering `500` on the first request.
- On MySQL, a migration that fails halfway says that the `CREATE`, `ALTER` or `DROP` before the failing statement
  are already committed, and a new migration file says to keep one of them per file.
- A file of the cache or of a JSON table is flushed to the disk before its rename, and its folder after it: it
  survives a crash or a power cut whole.
- A JSON table whose file holds a key that is not an id is an error instead of a table that skips that key.
- `APP_DEBUG` and `SESSION_COOKIE` refuse a value that is not a boolean (`APP_DEBUG=ture`) instead of reading it as
  `false`.
- The client address of `Throttle` is read as an IP address from end to end; an IPv4 address of `X-Forwarded-For`
  written as IPv6 (`::ffff:192.0.2.1`) counts as that IPv4 client.
- `orbel` stops its command on `SIGTERM` as on an interrupt.
- A JSON response escapes `<`, `>` and `&` (`\u003c`), so that no browser can read it as HTML, and its body no
  longer ends with a newline: the ETag of every response changes once.
- `/docs` serves its style and script as files (`/docs/docs.css`, `/docs/docs.js`) under
  `script-src 'self'; style-src 'self'`: the page runs no inline code and needs no nonce.
- The console reads and writes the project through its folder only: `orbel openapi -output` and the files of
  `make`, `version` and `ai install` cannot leave it, and a project without `go.mod` is an error instead of the
  module `app`.
- `null` on a field that is not nullable answers `422` "must not be null", instead of binding a zero value.
- Only `application/json` and the `+json` types of RFC 6839 are read as JSON: `text/json` answers `415`.
- A `412` of `If-Match` gives one message whether the resource changed or does not exist, so that it never tells
  which ids exist.
- The `title` of a problem is the reason phrase of RFC 9110: `Content Too Large` for `413`, `URI Too Long`,
  `Range Not Satisfiable`.
- A word that ends in `z` takes `es` in the plural, like `s`, `x`, `ch` and `sh`.
- PostgreSQL: an id too big for an `int4` answers `404`, not `500`; MySQL: a column named after a reserved word
  (`rank`) is quoted.
- A sorted list breaks ties by `id`, so that pages never repeat nor skip a row.
- The database storage keeps lists, objects and booleans: a `[]string` field is stored as JSON and read back, a
  boolean read as `1` or `0` from SQLite or MySQL fits its field.
- A constraint of the database (such as `UNIQUE`) answers `409`, never `500`, even when two requests race.
- SQLite waits up to 5 seconds for a lock (`busy_timeout`) instead of answering `500` under parallel writes.
- `NewStore` and `make` write the plural of an English noun: `Category` gives `categories`, not `categorys`.
- `If-None-Match: *` on a write answers `412` when the resource exists.
- A response that sets a cookie is `Cache-Control: no-store`.
- `POST /mcp` answers `-32700` to a body that is not JSON and `-32600` to a message without `jsonrpc: "2.0"` or
  `method`.
- A body that is not JSON answers `400` "The request body is not valid JSON."; a number out of range (`1e999`)
  answers `422` on its field.
- An upload takes the extension of its content when the content tells its type (`image/png` → `.png`).
- `orbel make api` writes the routes at the path of the document: `/v1/order_items` gives `/order_items`, not
  `/order-items`, so the generated API answers the paths of its OpenAPI document.
- A model starting with `u` takes `a` in the generated summaries: `Show a user`, not `Show an user`.

### Added

- Middlewares on a route, `route.Use(...)`, and on a router, `r.Use(...)`; groups of routes under a prefix,
  `r.Group("/admin", func(admin *orbel.Router) {...})`. A tool of `/mcp` goes through the middlewares of its route.
- `Sessions.Rotate(ctx, session)`: a new token for the same data, the old one ended, after a login or a change of
  password.
- `Store.First(ctx, filter)` and `Store.FindMany(ctx, ids)`: the first model of a filter, and the models of many ids
  in one read of the table.
- `orbel version new` copies the last `routes/vN.go` to `routes/vN+1.go` and registers it; `orbel version deprecate
  -sunset=2027-07-01 1` writes `app.Deprecate(...)` in `routes/api.go`.
- Fuzz tests of the JSON body and of `If-Match` and `If-None-Match`.
- `orbel.CORSWithCredentials(origin, more...)`: CORS with `Access-Control-Allow-Credentials: true`, for listed
  origins only (`*` panics).
- Rules `datetime` (RFC 3339), `lowercase` (stores the text in lower case, for `unique` emails) and `exists=table`
  (the id of a row of that table).
- `data.Nullable[T]`: a field that tells `null` from absent, for `PATCH` (`make resource` uses it for a nullable
  field); `Storage.Exists`.
- `make resource` takes the field type `array` (`[]string`); `make api` reads `format: date-time`.
- OpenAPI: `components.schemas.Problem`, `page` and `per_page` on a list, `400`, `404` and `422` answers; MCP tools
  of a list take `page` and `per_page`.
- CI job `Database servers`: the module `servers/` tests migrations and the store on PostgreSQL 17 and MySQL 8.4.

### Changed

- Routes are declared by typed handlers, `orbel.Get(r, "/users/{id}", user.Get)` and `orbel.Post`, `Put`,
  `Patch`, `Delete`, with a handler `func(r *orbel.Request, in In) (Out, error)`. The type of the input gives the
  rules of the route, so `Route.Input` and `orbel.Input[T]`, which panicked at the request on a wrong type, are
  gone. The type of the output gives the schema of the response and the pagination (`data.Page[T]`), so
  `Route.Paginated` is gone and `Returns` only gives the example. `orbel.None` is the input of a route that takes
  none and the output of a 204, and a nil pointer answers 204 instead of `{"data": null}`. `orbel.Handler` is
  `orbel.HandlerFunc[In, Out]`.
- `data.Nullable[T]` is `nullable.Value[T]`, in its own package `github.com/orbelhq/go-framework/nullable`, and its
  `ValueType` method is gone.
- A JSON body is decoded once, its numbers kept exact until the validation reads them by the kind of their field,
  and the input struct is filled by reflection instead of a second pass through JSON. An integer field takes every
  integer of its Go type exactly (`9007199254740993` was refused, past 2^53), and refuses a number written with a
  fraction or an exponent (`36.0`, `1e3`), as the PHP core does.
- `data.Paginated[T]` is `data.Page[T]`, the page asked is `data.PageRequest`, the sizes are
  `data.DefaultPageSize` and `data.MaxPageSize`, and `Store.Get` is `Store.Find`, beside `FindMany` and `First`.
- `Session.Token` is a method, `Session.CSRF` is `CSRFToken`, `SessionCookie` is `SessionCookieName`, and the
  cookie that removes the session is `Sessions.ExpiredCookie()` instead of `Sessions.Cookie(nil)`.
- `Config.SessionStore` keeps the sessions in a store that several instances share, such as Redis; nil keeps them
  in the cache of the API, as before.

- The rules of an input are compiled once, when the route is declared, into one typed field each: a request reads
  them without parsing a tag, and the OpenAPI document, the MCP tools and `make api` read their JSON Schema from one
  place. `orbel routes` lists the rules of a field kind first, in a fixed order: `string,email,required,max=80`.
- The console writes the errors of a command on the standard error, and the result alone on the standard output.
  With `-json`, a failure prints `{"error": "..."}` too, with what the command did before it failed (`orbel migrate
  -json` lists the migrations applied before the one that failed), so the output is always one JSON object. The
  messages of the errors start in lower case.
- `make resource`, `make api`, `version new` and `version deprecate` change `routes/*.go` through their syntax
  tree instead of searching their text: a function `V1` declared with other parameter names, a comment that
  mentions `app.Version(...)` or `app.Deprecate(...)`, and a `/v1` inside a string or a comment of the body no
  longer lead to a wrong edit. An error of syntax in `routes/*.go` gives its line and column.
- `orbel mcp` ends with an error on an input line longer than 1 MiB instead of stopping without a word.
- The access log writes one line per request at the debug level of the logger (`LOG_LEVEL=debug`), whatever
  `APP_DEBUG` says, instead of at the info level when `APP_DEBUG=true`; below that level it costs nothing.
- Request ids and upload names come from `crypto/rand.Text`: 26 characters of base32 (130 bits) instead of 16
  hexadecimal ones. Session tokens stay 256 random bits.
- `problem.Error` takes `Header http.Header` (several values, canonical names) instead of `Headers
  map[string]string`, and builds with `WithHeader`, `WithExtension` and `WithCause`. A 5xx problem with a cause
  logs it, never shows it. `Body` is `Document`, where no extension can replace `type`, `title`, `status` or
  `detail`; `Title` is no longer exported.
- `cache.Remember` gives the context to its compute function: `func(ctx context.Context) (T, error)`. `Get`
  leaves an expired entry on disk for `Prune`, so that it can never remove the entry a concurrent `Set` has just
  written.
- `orbeltest` fails the test on headers that do not come in pairs, and `Client.App()` gives the API of the client.

- A `POST` that returns a plain value answers `200`: a handler that creates a resource returns
  `orbel.Created(r.Location(user.ID), NewResponse(user))` for `201` with its `Location`. The result is no longer
  encoded twice to look for an `id`.
- A handler returns an `*orbel.Response` to choose its status and headers; `Response.WithCookie` replaces
  `Request.SetCookie`, and a response that sets a cookie is `Cache-Control: no-store`.
- A route that answers a page is declared `Paginated()`: only it reads `?page=` and `?per_page=`, and the OpenAPI
  document and its MCP tool declare them from that, not from a slice given to `Returns`.
- `If-Match` and `If-None-Match` are checked by the write handler with `r.CheckPrecondition(current)`, the resource
  it just read; a route whose handler does not call it ignores them, and a resource that does not exist answers
  `404`, as it would without the header (RFC 9110 §13.2.1).
- `Store.Paginate` and `Store.First` take the filter as a struct of the model's fields and the sort as an option,
  `data.SortBy("-name")`, instead of a key `sort` in the filter: a column named `sort` can be filtered. A field of
  the filter or of the sort that the model does not have is an error on both storages, where a JSON table ignored
  an unknown sort and a SQL table answered `500`.
- The SQL dialect is a type, `database.Dialect` (`database.SQLite`, `database.Postgres`, `database.MySQL`), instead
  of a string: `database.Open` returns it, `database.Migrate` and `data.NewSQLStorage` take it, and `App.Dialect()`
  returns it, or nil without a database. A misspelt dialect can no longer behave as SQLite.
- `app.Throttle` takes a name, which keys its counts in the shared counter: `app.Throttle("api", 60, time.Minute)`.
  Moving a line of code or running two versions side by side no longer mixes the counts of two throttles. A name
  that is not snake_case or is taken twice, fewer than one request and a window that is not a whole number of
  seconds panic when the throttle is declared.
- The configuration is read once: `orbel.LoadConfig(".env")` returns an `orbel.Config`, and `orbel.New(cfg)` builds
  the API from it and checks it. No setting is read from the environment after `New`: `HOST`, `PORT`,
  `UPLOAD_PATH`, `APP_VERSION` and `DATABASE_URL` included. An unknown `STORAGE_DRIVER`, a `PORT` out of 0 to
  65535 and a `SESSION_LIFETIME` out of 1 to 9223372036 seconds are errors.
- The fields of `App` are read through methods: `Config()`, `DB()`, `Dialect()`, `Storage()`, `Cache()` and
  `Sessions()`. `App.Name`, `App.Debug`, `App.Log` and `App.RateCounter` are fields of `Config` (`Log` is
  `Logger`); `App.Env` is gone. `App.Seeds` is `App.AddSeeds`, and `App.Routes` gives an iterator.
- `orbeltest.New` and `console.Run` take a builder `func(orbel.Config) (*orbel.App, error)`; `orbeltest.Config`
  gives the configuration of a test, with its storage, uploads and cache in temporary folders.
- `orbel migrate` goes through the new `database.MigrateURL`.
- `LoadConfig` reports the first wrong setting of `.env` only, instead of every one.
- The keys of `RateCounter` hold the client address, or its /64 network, in clear instead of a hash of it.
- `Run` logs `serving` with the attributes `name` and `address` instead of the text `Serving <name> on <address>`.
- Windows is not supported: the cache and the JSON tables flush their folder to the disk, which Windows refuses.
- `orbel up` runs `docker compose up --build --detach --wait`, `orbel logs` runs `docker compose logs --follow`
  and `orbel down` runs `docker compose down`; they take no arguments, and any other use goes through
  `docker compose` itself.
- `orbel check` runs the tests with `-race`, which needs cgo and a C compiler (`gcc` or `clang`).
- `App.Run(ctx)` serves until the context ends, and waits for its background tasks before it closes the database.
- A seed returns an error and `Seeder.Table` returns the error of the first row it cannot insert; `Seeder.Err` is
  removed.
- `config.Env.Bool` takes a fallback and returns an error; errors of `config` start with `config:`.
- The commands of the console are words and their flags those of the `flag` package, before the arguments:
  `orbel make resource Product name:string`, `orbel migrate status`, `orbel db seed`, `orbel openapi
  -output=openapi.json`, `orbel version deprecate -sunset=2027-07-01 1`; `-json` (or `--json`) on every command.
- The rules of an input are read from its validate tags into typed rules, without the text form
  `required|string|max:80`; `orbel routes` shows them as tags, `string,required,max=80`.
- The exported API is reduced to what a project uses, before 1.0 freezes it (see `UPGRADE.md`): `validation` and
  `mcp` move under `internal/`; `data.Table`, `data.Row`, `Storage.Table`, `console.New`, `console.Console` and
  `console.Runner` are no longer exported; `Route.Describe()` returns a `Description`; `database.Create` is
  `database.NewMigration`.
- `Sessions.Start` takes the data of the session as any value, such as a struct, kept as JSON; the handler reads it
  with `r.Session().Decode(&account)` instead of the map `Session.Data`.
- `Sessions.End` takes the session, as `Cookie` and `Rotate` do, instead of its token.
- Each `Throttle` counts on its own, so that one on a route adds to the one of `app.Use`, and counts in the memory
  of the process instead of `storage/cache`: exact under any load, with no file per client. `Config.RateCounter`
  takes a counter on a shared store for several instances.
- `RELEASES.md`, `SECURITY.md` and `UPGRADE.md` give the release and support policy, the security model and
  the changes to make for each version.
- The session cookie is `__Host-orbel_session` (prefix of RFC 6265bis: `Secure`, path `/`, no domain); a cookie
  `orbel_session` is no longer read.

## [0.11.1] - 2026-12-20

### Changed

- A rule `min` or `max` refuses `Inf` and `NaN` at declaration, like any argument that is not a number: the OpenAPI
  document could not encode them.
- CI requires every statement to be covered, from 90 % before.

### Security

- `Throttle` counts an IPv6 client by its `/64` network, so that a client cannot get a new counter by changing its
  address inside the block its provider hands out.
- `make:api` copies an enum into the code only when its values are words or numbers, and bounds the length of a text
  example: an OpenAPI document can no longer write Go code, nor stop the command with a negative or huge length.
- A tool call of `POST /mcp` goes through the middlewares of `app.Use`, as the HTTP request of its route does.
- `POST /mcp` takes `application/json` only (`415` otherwise) and refuses a foreign `Origin` (`403`), so that a page
  of another site cannot call a tool; a tool that requires a session is only listed to a request that has one.
- `If-Match` reads the `GET` route with its session and its input: a `401` when that route requires a session the
  request does not have, never an answer that tells whether a guessed body is right.
- A route reads `multipart/form-data` only when its input takes a file, and refuses a declared type that is not
  JSON even without a body (`415`), as a page of another site can send such a form without a CORS preflight.
- In debug on `127.0.0.1`, `App.Run` answers `421` to a request whose `Host` is not `localhost`, against DNS
  rebinding; it warns when `APP_DEBUG` is on for every network.
- `SESSION_LIFETIME` must be 1 second or more: 0 or less kept the sessions forever.
- `unique` only asks the storage about a value that passed the other rules of its field: an array or an object
  answered `500` with the database storage.
- An upload keeps its extension only when it is on a list of images, documents, sound, video and archives.
- `CORS` with a list of origins sends `Vary: Origin` on every response, and `/docs` forbids framing.
- Go 1.26.12 at least, the first 1.26 release without a known vulnerability of the standard library; CI also runs
  govulncheck with it.

## [0.11.0] - 2026-12-20

### Added

Every response follows the HTTP RFCs; a header that a middleware or a handler sets replaces the default.

- A JSON or text body of 1 KB or more is gzipped when `Accept-Encoding` takes gzip, with `Vary: Accept-Encoding`
  (RFC 9110). Its `ETag` ends with `-gzip`, and `If-Match` and `If-None-Match` accept both tags.
- `Cache-Control: no-cache` by default, `private, no-cache` for a request with `Authorization` or the session
  cookie (RFC 9111), `no-store` for a `401`.
- `Vary: Accept-Version` on a path without `/v{n}`.
- `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'` and `Referrer-Policy: no-referrer`.

### Changed

- `If-None-Match` compares weakly (RFC 9110): `W/"…"` answers `304` like `"…"`.
- A wrong or expired bearer token answers `WWW-Authenticate: Bearer error="invalid_token"` (RFC 6750).

## [0.10.0] - 2026-12-20

### Added

- A `GET` answers a strong `ETag`, the SHA-256 of its JSON, and `304` without a body when `If-None-Match` names it.
- `If-Match` on a `PUT`, `PATCH` or `DELETE` answers `412` when it does not name the current `ETag` of the `GET` of
  the same path, or when the resource is gone (RFC 9110): no client overwrites a change it has not seen. CORS
  exposes `ETag`.

### Security

- `TRUSTED_PROXIES` (addresses or ranges, `10.0.0.0/8,192.168.1.10`) names the proxies in front of the API: behind
  them, `Throttle` counts each client by its own address, the last one of `X-Forwarded-For` that is not a trusted
  proxy, instead of counting every client as the proxy. Empty by default, so `X-Forwarded-For` is never read and
  cannot be forged; a wrong entry is an error of `New`.
- `app.Run` removes the expired and damaged entries of the cache every hour with the new `Cache.Prune`: a session
  never used again or the rate-limit counter of a client gone no longer stays on disk until `orbel cache:clear`.
- On MySQL, `app.DB` runs one statement per query (`multiStatements=false`, even when `DATABASE_URL` asks for it):
  a query built from user input by mistake can no longer stack a second statement. `orbel migrate` opens its own
  connection with `database.OpenForMigrations`, which allows the several statements of a migration file.

## [0.9.1] - 2026-12-20

### Fixed

- A value that passes the rules but does not fit the Go type of its field, such as `["a", 1]` for a `[]string`,
  answers `422` with the error of the field, not `500`.
- `numeric` refuses `Inf` and `-Inf`: `?weight=Inf` answers `422`, not `500`.

## [0.9.0] - 2026-12-20

### Changed

- **Breaking.** The input of a route is a struct: `.Input(users.CreateParams{})` replaces `.Rules(orbel.Rules{...})`.
  Its rules come from the Go types and the `validate` tags of its fields (`validate:"required,email,max=80"`,
  `oneof=draft published`, `unique=users`), and the handler reads it with `orbel.Input[users.CreateParams](r)`.
  `orbel.Rules`, `orbel.Input` (the map) and `r.Input()` are gone.
- **Breaking.** `data.Repository[T]` is `data.Store[T]` (`data.NewStore[User](app.Storage)`); `Create`, `Update`,
  `Paginate` and the rows of `Seeder.Table` take structs, read through their json tags.
- **Breaking.** `orbel.Collection(page, Resource)` is `data.MapPage(page, NewResponse)`: a response is a struct with
  json tags, so the JSON keys keep the order of its fields.
- **Breaking.** `orbeltest.Response` gives `Status`, `Header` and `Body`, and `Decode(&v)` reads its JSON: tests
  compare them with plain `if`, the assertions `AssertOK`, `AssertJSONPath`... are gone.
- `make:resource` and `make:api` write the model, `CreateParams` and `UpdateParams` with their tags, the `Response`
  and a test of plain Go.

- **Breaking.** `DATABASE_URL` opens the database, as the Go drivers read it: `sqlite:storage/database.sqlite`,
  `postgres://user:password@host:5432/name`, `mysql://user:password@host:3306/name`. It replaces `DB_CONNECTION`,
  `DB_DATABASE`, `DB_HOST`, `DB_PORT`, `DB_USERNAME` and `DB_PASSWORD`; the dialect of PostgreSQL is `postgres`.
  `database.Open` takes the URL.
- **Breaking.** `app.Deprecate(version, since, sunset)` takes `time.Time` values; a zero sunset means not decided.

### Fixed

- The `meta` of a page keeps the order `page`, `per_page`, `total`, `last_page`.

## [0.8.3] - 2026-12-20

### Fixed

- A damaged cache file is read as a missing entry, which the next `Set` replaces, as in PHP: a damaged entry of the
  rate limit answered `500` to its client until the window ended.

## [0.8.2] - 2026-12-20

### Fixed

- A JSON table no longer gives the id of a deleted row to the next row, like an auto-increment key in SQL: a client
  holding `/v1/products/2` could otherwise read or change a different product after a delete. The deleted id stays
  in the file as `null`.
- `orbel make:resource Product price:integer` says only that the field is wrong, instead of also asking for a model
  in PascalCase.

## [0.8.1] - 2026-12-20

### Security

- `App.Run` listens on `HOST`, `127.0.0.1` by default, instead of every network interface: in debug, the API, its
  error details and `/docs` were open to the local network. A container sets `HOST=0.0.0.0`.
- A page past `math.MaxInt / per_page` answers `400` instead of overflowing its offset into a `500`.
- `Cache.Clear` (and `orbel cache:clear`) only removes the files the cache wrote, so a `CACHE_PATH` set to the wrong
  folder never loses other JSON files.
- Dependabot updates the Go modules every week.

## [0.8.0] - 2026-12-20

### Changed

- Go idioms before 1.0, which break the API of 0.x:
  - Every call that reads or writes takes a `context.Context` first: the repositories
    (`users.Get(r.Context(), r.ID())`), `Table`, `Storage.Unique`, the `Seeder` and seeds
    (`func Seed(ctx context.Context, seed *data.Seeder)`), the cache and `cache.Remember`, the sessions,
    `database.Migrate` and `database.Status`, `validation.Validator.Validate` and the MCP tools. A canceled
    request stops its SQL queries.
  - `orbel.New()` returns `(*App, error)` instead of panicking on a wrong setting (`.env`, `LOG_LEVEL`,
    `SESSION_LIFETIME`, `DB_CONNECTION`, `STORAGE_DRIVER`), and `config.Env.Int` returns an error.
  - `App.Run()` returns an error instead of exiting the process. On an interrupt or SIGTERM it lets the requests in
    flight finish for up to 10 seconds, then closes the database.
  - `console.Run(routes.API, args)` and `orbeltest.New(t, routes.API)` take the builder of the API,
    `func() (*orbel.App, error)`.
  - A missing model is a `*data.NotFoundError`, which the API answers with `404`, instead of an HTTP problem built
    in `data`. `Sessions.Find` returns `orbel.ErrNoSession` for an unknown token instead of `nil, nil`.
  - The HTTP methods use the `http.Method*` constants.
- The lint allows 5 parameters: 4, plus the `context.Context`.
- Clearer names: `orbeltest.Response.AssertOK` (was `AssertOk`), `validation.Cast` (was `validation.Query`: it casts
  the query string to the types of the rules), `data.Paginated.Data` (was `Values`). `orbel.Collection` maps a page
  itself, so `data.Map` is gone.

### Fixed

- `/mcp` is checked before the MCP tools are listed: other requests no longer build the tool list.
- `orbel make:api` no longer appends to the arguments of the command line to find its default file.
- `Throttle` answers `500`, logged, when the cache fails, instead of letting every request through without counting
  it. It is now a method of the app, `app.Use(app.Throttle(60, time.Minute))`, which gives it the cache and the
  logger.
- A wrong argument of a rule (`max:eighty`, `in` or `unique` without values) panics when the routes are declared,
  like an unknown rule, instead of validating against 0 or panicking on the first request.
- `POST /mcp` answers `413` beyond 1 MB, like every other body, instead of reading a cut message.
- The JSON tables are written through a temporary file and a rename, like the cache: a crash can no longer leave
  half a file.
- The processes of `orbel check`, `up`, `down` and `logs` stop with the command: `console.Runner` takes a
  `context.Context`.

### Security

- `Throttle` counts concurrent requests of a process under a lock: parallel requests could read the same count and
  go past the limit. Each client now has one cache entry, which expires with its window, instead of one file per
  window that was never deleted.

## [0.7.0] - 2026-12-20

### Added

- `orbel make:api openapi.json`, design first: each `POST /v1/products` of an OpenAPI document (JSON) with a JSON
  body becomes the domain `internal/products` and its routes, with the rules read from the schema of the body
  (`required`, types, `email`/`uri`/`date`/`uuid` formats, `min`/`max`, `enum`). A new version gets
  `routes/v2.go` and its `app.Version(2, V2)` line; an existing domain is left as it is.

### Changed

- `orbel make:resource` adds the routes call to `V1` itself, and writes the rules of the routes as variables
  (`createProductRules`, `changeProductRules`) and the example on one line per field.

### Security

- A panic in a handler answers `500` as a problem, logged with its stack, instead of dropping the connection; its
  message only reaches the client in debug. `http.ErrAbortHandler` still aborts the connection.
- `App.Run` sets read, write and idle timeouts (1 min, 1 min, 2 min) besides the header timeout, so a slow client
  cannot hold a connection open.

## [0.6.0] - 2026-12-20

### Added

- `orbel ai:install` copies the skills of `.ai/skills` to `.claude/skills` and `.agents/skills`, for the agents
  that read them there.
- `orbel mcp`: the development MCP server on stdio, for the AI agents that write the project, with the tools
  `routes`, `openapi` and `check`.
- `.MCP()` on a route exposes it as a tool of `POST /mcp` (`get_v1_users_id` for `GET /v1/users/{id}`), with
  its path parameters and rules as input schema; a call runs through the same validation, session and handler.
- `.Returns(example)` on a route documents its response in the OpenAPI document and `/docs`: the schema of the
  data envelope, read from the example, with the example itself. A slice documents a page and its `meta`:
  `.Returns([]orbel.JSON{users.Resource(ada)})`.
- `orbel about` shows the versions of Orbel and Go, the environment, debug, the database and the number of routes.
- Seeds: `app.Seeds(seeds.Run)` with `func Run(seed *data.Seeder)` and
  `seed.Table("users", 20, func(fake *data.Fake, n int) data.Row {...})`; `orbel db:seed` runs them. `data.Fake`
  makes names, emails, words, sentences, numbers, booleans, dates and `data.Pick(fake, values)`, the same on
  every run.
- `orbel up`, `orbel down` and `orbel logs` run `docker compose` with the other arguments.
- `orbel make:resource OrderItem name:string price:float in_stock:bool` writes a domain: the model, the resource,
  the handler and an HTTP test in `internal/orderitems/`, and its routes in `routes/order_items.go`, served by
  adding `orderItemRoutes(r, app)` to `V1`, with an `Example` for `.Returns(...)`. Field types are `string`, `int`,
  `float` and `bool`.
- Uploads: a `multipart/form-data` body (10 MB at most) gives its fields, typed by their rules, and its files.
  The rules `file` and `image` (JPEG, PNG, GIF or WebP, read from the content), `max:2048` in KB for a file,
  `r.Input().File("avatar")`, and `app.Upload(file, "avatars")` that stores it in `storage/uploads/avatars`
  (`UPLOAD_PATH`) under a random name, without an extension a server or a browser could run.
- `orbeltest`: `api.PostForm(path, orbeltest.Form{"name": "Ada", "avatar": orbeltest.File("ada.png", content)})`.
- Session cookie, for a browser: with `SESSION_COOKIE=true`, a route with `.RequireSession()` also accepts the
  `orbel_session` cookie, and then needs `X-CSRF-Token: <session.CSRF()>` on a `POST`, `PUT`, `PATCH` or
  `DELETE` (`403` otherwise). `r.SetCookie(app.Sessions.Cookie(session))` gives the cookie (HttpOnly, Secure,
  SameSite=Lax), `app.Sessions.Cookie(nil)` removes it.
- OpenAPI: a route with a file takes `multipart/form-data`, the file is a `binary` string.

### Changed

- `orbeltest.New` gives each test its own empty cache (`CACHE_PATH`), as it does for the storage and uploads.
- `415` reads "Send the body as application/json, or multipart/form-data with files.", as in the PHP core.

## [0.5.0] - 2026-12-20

### Added

- A SQL database with `database/sql`: `DB_CONNECTION` (`sqlite`, `pgsql` or `mysql`) with `DB_DATABASE`,
  `DB_HOST`, `DB_PORT`, `DB_USERNAME` and `DB_PASSWORD` opens `app.DB`. The project imports the driver:
  `modernc.org/sqlite`, `github.com/jackc/pgx/v5/stdlib` or `github.com/go-sql-driver/mysql`.
- `STORAGE_DRIVER=database` keeps the tables of every `Repository[T]` in the database instead of JSON files, with
  the same filters, sort, pages and `unique` rule.
- `orbel migrate` applies the `.sql` files of `database/migrations` not applied yet, each in a transaction;
  `orbel migrate:status` lists them; `orbel make:migration create_posts` writes the next one.

## [0.4.0] - 2026-12-20

### Added

- `app.Deprecate(1, "2026-12-20", "2027-07-01")` deprecates a version: its responses carry `Deprecation`
  (RFC 9745) and, when a sunset date is given, `Sunset` (RFC 8594).
- `app.Cache`: values kept for a while in `storage/cache` (`CACHE_PATH`), one JSON file per key, shared by every
  process. `Get`, `Set` with a duration, `Delete`, `Clear`, and `cache.Remember(app.Cache, key, ttl, compute)`.
  `orbel cache:clear` empties it.
- Sessions with an opaque Bearer token: `app.Sessions.Start(data)` after a login returns the token,
  `.RequireSession()` on a route answers `401` (with `WWW-Authenticate: Bearer`) without a valid
  `Authorization: Bearer <token>`, the handler reads `r.Session().Data`, and `app.Sessions.End(token)` logs out.
  Only a SHA-256 of each token is stored, in the cache, for `SESSION_LIFETIME` seconds (7200).
- `orbel.Throttle(app.Cache, 60, time.Minute)` limits each client (by IP address) to a number of requests per
  window: beyond it, `429` with `Retry-After`. Every response carries `RateLimit-Limit`, `RateLimit-Remaining` and
  `RateLimit-Reset`. Add it with `app.Use(...)`.
- `config.Env.Int(name, fallback)`.
- `orbeltest`: `response.JSONPath("data.token")` returns a value of the body, to reuse it in the next request.

## [0.3.0] - 2026-12-20

### Added

- Middlewares, the standard way: `app.Use(...)` takes `func(next http.Handler) http.Handler`, first one
  outermost. They also wrap the 404, 405 and OPTIONS answers, not `GET /health`.
- `orbel.CORS()` lets browsers call the API from other origins (any origin by default, or
  `orbel.CORS("https://app.example.com")`): it answers preflight requests and adds the CORS headers to every
  other response, errors included.
- Every response carries `X-Request-Id`: the id given by the client when it is safe (up to 64 letters, digits,
  `.`, `_` or `-`), a new random id otherwise. Handlers read it with `r.RequestID()`, and internal errors log it.
- With `APP_DEBUG=true`, one log line per request: method, path (without the query string), status, duration and
  request id.
- Every response carries `X-Content-Type-Options: nosniff`.
- `app.OpenAPI()` builds the OpenAPI 3.1 document of the routes: path parameters, query parameters or JSON body
  from the rules, responses and errors. `orbel openapi` prints it, `--output=openapi.json` writes it.
- With `APP_DEBUG=true`, `GET /openapi.json` serves the document and `GET /docs` a page to read and try the routes.

## [0.2.1] - 2026-12-20

### Fixed

- `list --json` gives `{"version": ..., "commands": [...]}`, as the global `orbel` command expects.

## [0.2.0] - 2026-12-20

### Changed

- Path parameters are read the standard way, with `r.PathValue("slug")`; `Request.Param()` is removed.
  `r.ID()` and `r.Int("user_id")` stay.
- The function that answers a route is an `orbel.Handler` (was `orbel.Action`), and `orbel routes` names it
  `users.Handler.Get`.

## [0.1.0] - 2026-12-20

### Added

- Versioned routes: `app.Version(1, routes.V1)` serves a version under `/v1`, `Accept-Version: 1` selects it
  without the prefix. `{id}` and `{..._id}` only match integers.
- `404`, `405` with `Allow`, `OPTIONS` answered with `204` and `Allow`, `HEAD` answered by the `GET` route.
- Validation on the route (`required`, `nullable`, `string`, `integer`, `numeric`, `boolean`, `array`, `email`,
  `url`, `date`, `uuid`, `min`, `max`, `in`, `unique`), with `422` errors listing every failing field.
- Handlers `func(*orbel.Request) (any, error)`: `{"data": ...}` envelope, `201` with `Location` for a `POST`,
  `204` for `nil`, pages with `meta` (`?page=2&per_page=20`, 100 at most).
- `data.Repository[T]`: a model stored in a JSON table named after it (`User` in `storage/data/users.json`),
  with `Paginate` (filters and `sort`), `Get`, `Create`, `Update` and `Delete`; an unknown id answers `404`.
- Errors as `application/problem+json` (RFC 9457) with `problem.New`; internal messages hidden outside debug,
  and logged.
- `.env` configuration, `log/slog` logger on the standard error (`LOG_LEVEL`), `GET /health`.
- `orbeltest`: requests without a server and chained assertions.
- `console`: the project command, with `list`, `routes`, `check` and `serve`, and `--json` output.
- Strict quality gate: gofmt, go vet, golangci-lint (size, complexity, duplication, gosec), 90 % coverage,
  govulncheck, CI on Go 1.26 and 1.27.

[Unreleased]: https://github.com/orbelhq/go-framework/compare/v2.11.0...main
[2.11.0]: https://github.com/orbelhq/go-framework/compare/v2.10.0...v2.11.0
[2.10.0]: https://github.com/orbelhq/go-framework/compare/v2.9.1...v2.10.0
[2.9.1]: https://github.com/orbelhq/go-framework/compare/v2.9.0...v2.9.1
[2.9.0]: https://github.com/orbelhq/go-framework/compare/v2.8.0...v2.9.0
[2.8.0]: https://github.com/orbelhq/go-framework/compare/v2.7.0...v2.8.0
[2.7.0]: https://github.com/orbelhq/go-framework/compare/v2.6.0...v2.7.0
[2.6.0]: https://github.com/orbelhq/go-framework/compare/v2.5.0...v2.6.0
[2.5.0]: https://github.com/orbelhq/go-framework/compare/v2.4.0...v2.5.0
[2.4.0]: https://github.com/orbelhq/go-framework/compare/v2.3.0...v2.4.0
[2.3.0]: https://github.com/orbelhq/go-framework/compare/v2.2.0...v2.3.0
[2.2.0]: https://github.com/orbelhq/go-framework/compare/v2.1.0...v2.2.0
[2.1.0]: https://github.com/orbelhq/go-framework/compare/v2.0.0...v2.1.0
[2.0.0]: https://github.com/orbelhq/go-framework/compare/v1.1.0...v2.0.0
[1.2.0]: https://github.com/orbelhq/go-framework/compare/v1.1.1...v1.2.0
[1.1.1]: https://github.com/orbelhq/go-framework/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/orbelhq/go-framework/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/orbelhq/go-framework/compare/v0.12.0...v1.0.0
[0.12.0]: https://github.com/orbelhq/go-framework/compare/v0.11.1...v0.12.0
[0.11.1]: https://github.com/orbelhq/go-framework/compare/v0.11.0...v0.11.1
[0.11.0]: https://github.com/orbelhq/go-framework/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/orbelhq/go-framework/compare/v0.9.1...v0.10.0
[0.9.1]: https://github.com/orbelhq/go-framework/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/orbelhq/go-framework/compare/v0.8.3...v0.9.0
[0.8.3]: https://github.com/orbelhq/go-framework/compare/v0.8.2...v0.8.3
[0.8.2]: https://github.com/orbelhq/go-framework/compare/v0.8.1...v0.8.2
[0.8.1]: https://github.com/orbelhq/go-framework/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/orbelhq/go-framework/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/orbelhq/go-framework/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/orbelhq/go-framework/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/orbelhq/go-framework/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/orbelhq/go-framework/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/orbelhq/go-framework/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/orbelhq/go-framework/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/orbelhq/go-framework/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/orbelhq/go-framework/releases/tag/v0.1.0
