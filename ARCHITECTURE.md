# Architecture

## Start

`orbel.New(cfg, bootstrap.API)` opens the database, then calls the declaration of the project, which gives the `App` its
middlewares (`Use`), the problems of its pure domains (`Problems`), its versions (`Versions`), its seeds (`Seeds`), its
deprecated versions (`Deprecate`, `DeprecationLink`), then its domains (`Domains`, domains.go). `New` then
compiles the routes once: the input of each handler into its fields and rules, its output into a status and a schema, its
path into the tree, its middlewares into one handler. It returns every mistake of the declaration in one error, so that a
wrong route stops the start and never answers a request.

`App` holds what was declared, and `server` (handler.go) what answers: the tree of the routes, the entry points and the
handler inside the middlewares. `New` makes it once the declaration ended, and no request changes it.

A route is a value: `orbel.Get("/users/{id:int}", handler.Show)` holds the types of its handler, and
`app.Domains` mounts the routes of each domain under `/v1`, and under the prefix of each later version that is open, from
the entry of that version or else from the one before. `app.Version(1, routes)` mounts those of an API without folders,
such as a test, and `app.Routes(payments.Webhooks(app))` those without a version. Its methods return a changed copy. Mounting makes it a
`mountedRoute` (version.go), with its whole path, its segments and its chain of middlewares: the tree, the server and the
tools hold a pointer to it, and no request copies it.

## Request flow

```text
net/http → App.ServeHTTP → server (handler.go): X-Request-Id, in each record logged with the context of the
                                       request too (requestid.go), with the trace_id of a valid traceparent, one log line per
                                       request at the debug level (accesslog.go),
                                       default headers (headers.go): Cache-Control, nosniff, CSP, Referrer-Policy, Vary
  1. GET /health, GET /ready        → 200 {"data": {"status": "ok"}}; /ready adds "database": "read_only"
                                       while the database refuses the writes, and answers 503 while it does not
                                       answer, nor what the project checks
                                       (probes.go); the entry points are one table by path; another method gets a 405
                                       at step 5, unless a route of the project takes it
  2. the Host of the request        → 421 unless it is this computer or one of APP_HOSTS (hosts.go): always in debug,
                                       with APP_HOSTS only otherwise; no DNS rebinding
     GET /openapi.json, GET /docs   → OpenAPI 3.1 document and a page to try the routes, in debug only (docs.go)
  3. Accept-Version: 1              → /users becomes /v1/users, and /v1/users/ is /v1/users (version.go): the
                                       middlewares read the path that the router matches
                                       and the context ends shortly before Timeouts.Write (request.go)
  4. middlewares of app.Use         → CORS (cors.go), Throttle (throttle.go), first one outermost
     POST /mcp                      → the routes marked MCP() as tools (mcp.go): application/json only (415), no
                                       foreign Origin (403); a tool call runs the session, the middlewares of its
                                       route and its validation, inside those of app.Use, which ran once for the
                                       message; a tool that requires a session is only listed to a request that has one
  5. find the path (path.go,        → 404, 405 with Allow, OPTIONS 204 with Allow, HEAD runs GET; a tree of
     tree.go)                          segments walked in O(segments): fixed, then {id:int}, then {key:uuid}, then a
                                       text; a segment that holds a slash, a NUL or bytes that are not UTF-8 once
                                       decoded is no match; Deprecation, Sunset and Link for a deprecated version
  6. the middlewares of the route   → those of its groups, then its own (route.go)
  7. RequireSession()               → 401 without a valid Authorization: Bearer token (session.go)
     Precondition()                 → 412 for an If-Match that the route does not check, 428 without the one that
                                       RequirePrecondition() needs (conditional.go)
  8. read the input (input.go)      → each field of the struct from where its tag says, path, query or json; the JSON
                                       body (body.go: 400, 413, 415, also for a Content-Encoding or a format
                                       of patch; a cut body is 400), or multipart/form-data on a
                                       route that takes a file; an array of a query or a form takes its repeated key;
                                       ?page= and ?per_page= only on a route whose handler answers a store.Page (400
                                       out of range)
  9. validate it with its rules     → 422 with every failing field, by its path: lines.0.quantity
 10. call the handler               → (output, error); orbel.Precondition (conditional.go) gives If-Match and
                                       If-None-Match to the write of the table, which compares them with the row it
                                       holds (412), and orbel.VersionPrecondition to a use case, which
                                       compares them with the version of an aggregate, which
                                       orbel.IfMatchVersion gives to one that compares by itself; a handler that compared no
                                       If-Match on a route that declares it is a logged 500
 11. write the output (output.go,   → a Response as it says, 201 + Location for Created, 202 for Accepted, 204 for None, 200 otherwise,
     response.go)                      in {"data": ...}; a Set-Cookie makes it no-store; a value that JSON cannot encode
                                       is a logged 500; what shows a resource, a GET or a write that
                                       answers what its GET does, has an ETag, the version of a Versioned one, and so
                                       has the 200 of a POST that answers a Versioned one; a GET answers 304 to a
                                       matching If-None-Match; a JSON or text body of 1 KB or more is gzipped by
                                       Accept-Encoding
Any error (failure.go)              → application/problem+json: a *problem.Error as it says, a refusal of domain by its
                                       kind (409, 404, 422), an error of the project as app.Problems says, any other
                                       one a logged 500; Cache-Control: no-store and a challenge on a 401; the instance is the
                                       id of the request. Once the client left, a failure is a line at the debug level
```

## A request sent twice

`orbel.Post(...).Idempotent()` keeps its answers in the table `idempotency_keys` (idempotency.go, idempotency_store.go),
inside the middlewares of the route and the session: a client is signed in before it gets an answer kept for it. The row
is named by a hash of the account of the session (or else of the actor of `WithActor`, or of `Authorization`), the method,
the path and the key.

`orbel make migration idempotency` writes the table, and `orbel.New` refuses an Idempotent route without it.

1. `claim` stores the row, committed at once, for a lease of 60 seconds: the same request answers `409`, with what is left
   of the lease in `Retry-After`, then the answer that was kept, with `Idempotent-Replayed: true`.
2. `keep` opens the transaction of the handler, and holds the row in it. The answer is written there, beside what the
   handler writes: a crash leaves both or none.
3. An error, a panic or a `5xx` rolls all of it back and gives the key up. After a crash, the end of the lease does.

A handler that outlasts its lease still holds its row: another request waits for it on the lock, then reads its answer, or
gets a `503` when the wait is too long, 5 seconds on SQLite.

## The writes of SQLite

A SQLite file takes one write at a time, and its lock keeps no order: each write that waits asks again now and then, so
one could wait for seconds behind those that came later. The writes of a `store.Storage` run in the order in which they
came (`database/turns.go`), a statement alone as a `Transaction` does. Each takes its turn, then its connection
(`store/turned.go`): the reads find one while writes wait. A query of the project that writes, such as an
`INSERT ... RETURNING`, takes a turn too. After 5 seconds, a write gets a `503`, with `Retry-After`.

Another process, and a write made on `app.DB()` without its `InTurn`, are not in this order: they meet at the lock of the
file. PostgreSQL and MySQL lock rows, and have no turns.

## Packages

The names after ↳ are the modules of the [reference schema](https://github.com/orbelhq/.github/blob/HEAD/docs/architecture/REFERENCE-SCHEMA.md),
the same in every language. `graph_test.go` declares which package uses which, and fails on any other import out of the tests.

| Package | What it does |
| --- | --- |
| `orbel` | The modules that share the request and the route, a file or a few each. Splitting them would take a cycle or exported internals, as `net/http` keeps its server, its mux and its cookies in one package |
| ↳ Foundation | The app, its serving with timeouts and a graceful stop, the life of a request, the probes, the hosts: `orbel.go`, `orbel_pool.go`, `serve.go`, `handler.go`, `probes.go`, `hosts.go` |
| ↳ Http | The input and the output of the handlers, the headers, `ETag`, `If-Match` and gzip, the problem of an error, the trusted proxies: `input.go`, `body.go`, `request.go`, `output.go`, `response.go`, `headers.go`, `conditional.go`, `gzip.go`, `failure.go`, `failure_log.go`, `proxy.go` |
| ↳ Routing | The routes, their tree, the versions, the OpenAPI document and `/docs` (`docs/` holds the page): `route.go`, `path.go`, `tree.go`, `version.go`, `openapi.go`, `jsonschema.go`, `docs.go` |
| ↳ Session | Bearer sessions, with the store that keeps them: `session.go`, `session_*.go` |
| ↳ Throttle, Cors | The rate limit and the connections by client IP, and CORS: `throttle.go`, `throttle_store.go`, `throttle_connections.go`, `cors.go` |
| ↳ Idempotency | The answers of a request sent twice: `idempotency.go`, `idempotency_store.go` |
| ↳ Config | The configuration of the app, read once from `.env` (`LoadConfig`): `config.go`, over the package `config` |
| ↳ Log | One line per request, and the `request_id` of each record: `accesslog.go`, `requestid.go` |
| ↳ Filesystem | The files that the clients sent: `upload.go` |
| ↳ Mcp | `POST /mcp`, the routes as tools: `mcp.go`, `mcp_call.go`, over `internal/mcp` |
| `domain` | The refusals of a business rule, which know nothing of HTTP: `Refused`, `NotFound`, `Taken` |
| `problem` | The part of Http that a handler returns: `*problem.Error`: an HTTP status, a type, a title, a detail, extensions and headers |
| `store` | The module Data, whose name says nothing in Go: `Table[T]`, the typed table of a model in the database, `KeyedTable[T, ID]` when the domain gives the id, a text, with its filters, `SortBy`, pages and `Change`, which applies a rule to the row it holds; transactions, seeds and fake values; `replica.go`, the same storage read in a replica, which refuses the writes |
| `database` | Opens `DATABASE_URL`, and the replica of `DATABASE_READ_URL` in sessions that only read, with `database/sql` and gives its `Dialect` (SQLite, PostgreSQL, MySQL, whose dialect MariaDB has too); `connection.go` marks the errors of an outage, `switchover.go` leaves a server that no longer takes the writes, `turns.go` orders the writes of SQLite, `abandoned.go` ends on MySQL the statement of a request that ended; with `OnConflict` for the row that an `INSERT` finds there already, the foreign keys of SQLite on; applies `database/migrations/*.sql` on one connection, each file once when two runs meet, `migrate_alone.go` out of a transaction on PostgreSQL for the file that asks for it, refusing on SQLite a file that leaves more rows without their parent row, and writes the next one |
| `nullable` | `Value[T]`, a field of an update that a PATCH sets, clears with null or leaves as it is |
| `cache` | Values kept for a while in `storage/cache`, one JSON file per key; `Remember` |
| `config` | Reads `.env`; the process environment wins |
| `orbeltest` | The module Testing: requests without a server, to an API whose cache and uploads live as long as the test; its database is a new SQLite file, or `app_test` on the server of `DATABASE_URL`, which `database.go` empties before each test |
| `console` | The project command: `console.Run(bootstrap.API, os.Args[1:])`. `commands.go` lists the commands; `output.go` renders a result as text or JSON; `resource.go`, `make.go` and `templates/` write a domain, from `schema.go` and `document.go` for an OpenAPI document; `bootstrap.go` and `version.go` change `bootstrap/app.go` through its syntax tree; `golangci.yml` holds the lint rules of `orbel check`, and `packages.go` the folders that may hold the Go code of a project |
| `internal/validation` | Compiles the rules of an input struct from its types and `validate` tags into typed fields, once (a wrong rule stops the start), validates a value and gives the JSON Schema of the same rules to the OpenAPI document and the MCP tools |
| `internal/mcp` | JSON-RPC of the Model Context Protocol, whatever the transport: the version 2026-07-28, whose requests each carry their version, and those before it, which start with `initialize`; `version.go` holds what differs |
| `internal/atomicfile` | Writes a file whole through a flushed temporary file and a rename |
| `internal/domains` | Finds the domains of a project in the folders of `internal/`, and writes `bootstrap/domains_gen.go`, which imports them. It reads the source without compiling it. `make resource`, `make api` and `go generate ./...` write the file, the last one through `cmd/domains`; `orbel check` and `orbeltest.New` refuse a file that is not up to date |
| `internal/noun` | The plural and the singular of an English noun, for table names and `make` |
| `internal/strictlint` | Checks the limits of AGENTS.md that golangci-lint does not: nesting, lines of a function, parameters, vague names, linter directives, generated files, files that the build leaves out, code in C or assembly, and the role of each file of a domain (`roles.go`), flat or in layers, and of `bootstrap/` with its `middleware/` (`layers.go`). `CheckTables` reads the types of a whole project (`project.go`) to find who reaches the tables: `storage.go` lists the types that give them, `stores.go` follows what leads to them, `tables.go` says what each file may do, and `uses.go`, `given.go` and `module.go` check it. Its test fails on any finding; `orbel check` runs it on a project |

The nested module `servers/` holds the tests that need a PostgreSQL, MySQL or MariaDB server (`DATABASE_URL`), with their
drivers, so that the core keeps no dependency on them. The CI job `Database servers` runs them.

`make lint` also checks what the core gives a project: `scripts/rules.sh` runs the rules of `orbel check` on the code of
`console/testdata/bypasses/`, which a project would hide, and `scripts/generated.sh` makes a project with
`make resource`, `make api` and `make seed`, then lints and tests the code they write.

## Extension points

- **A validation rule**: a line of `tagRules` in `internal/validation/tag.go`, a field of `Field`, its check in
  `check.go` or `text.go`, its JSON Schema in `schema.go`. Then a case in `internal/validation/*_test.go`.
- **An error**: a business rule returns an error of `domain`; a domain in layers, which imports nothing of Orbel, returns
  its own, and its module gives it a problem with `app.Problems(orbel.ProblemOf[*domain.ClosedError](409))`; a handler that speaks HTTP returns
  `problem.New(status, detail)`; never write a response by hand.
- **A middleware**: a standard `func(next http.Handler) http.Handler`, registered with `app.Use(...)`, on a group or on a
  route. To stop a request, write a problem document (`application/problem+json`). One of `app.Use` runs once per HTTP
  request, a message of `POST /mcp` included: guard a part of the API with a group, whose middlewares also run for a
  tool call.
- **A standard handler**: `app.Handle(method, path, handler)` (version.go) puts it in the tree of the routes, inside the
  middlewares of `app.Use`. It writes its answer itself and is in no OpenAPI document. Its body is
  limited to 1 MiB, or to its `MaxBody`, and its context has no deadline without its `Deadline` (`handlerOf`, request.go).
- **A command**: add it to a list of `console/commands.go`, named by its words (`make resource`), with `needsApp` when it
  reads the API (the others run without `.env`), `tool` to give it to `orbel mcp`, its flags besides `--json`, and a test
  in `console/console_test.go`. Its run returns a result (a struct with json tags and a `text()`) and an error, never
  prints: the console writes the result as text or JSON, the error on the standard error (or as `{"error": ...}` with
  `--json`), and exits with 0, 1, or 2 for a `usage(...)` error.
