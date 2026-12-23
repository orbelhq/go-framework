# Architecture

## Request flow

```text
net/http → App.ServeHTTP (handler.go): X-Request-Id, in each record logged with the context of the request too (requestid.go), one log line per request at the debug level (accesslog.go), default headers
                                       (headers.go): Cache-Control, nosniff, CSP, Referrer-Policy, Vary
  1. GET /health                    → 200 {"data": {"status": "ok"}}; the entry points are one table by path
  2. the Host of the request        → 421 unless it is this computer or one of APP_HOSTS (hosts.go): always in debug,
                                       with APP_HOSTS only otherwise; no DNS rebinding
     GET /openapi.json, GET /docs   → OpenAPI 3.1 document and a page to try the routes, in debug only (docs.go)
  3. Accept-Version: 1              → /users becomes /v1/users, and /v1/users/ is /v1/users (match.go): the
                                       middlewares read the path that the router matches
  4. middlewares of app.Use         → CORS (cors.go), Throttle (throttle.go), first one outermost
     POST /mcp                      → the routes marked MCP() as tools (mcp.go): application/json only (415), no
                                       foreign Origin (403); a tool call goes through the middlewares again, in
                                       the context of the /mcp request (a Throttle counts it once), and a tool
                                       that requires a session is only listed to a request that has one
  5. match the route (match.go,     → 404, 405 with Allow, OPTIONS 204 with Allow, HEAD runs GET; paths are
     tree.go)                          split once when declared into a tree of segments walked in O(segments):
                                       fixed segment, then integer, then non-empty text; an {id} too large for an
                                       int, or a text that is not UTF-8 or holds a NUL, is no match; the route
                                       middlewares are built once, at
                                       its first request; Deprecation and Sunset for a deprecated version
                                       (deprecation.go)
  6. RequireSession()               → 401 without a valid Authorization: Bearer token (session.go)
  7. read the input                 → query string (GET, HEAD) or JSON body (400, 413, 415; a cut body is
                                       400); multipart/form-data only on a route that takes a file (input.go);
                                       an array of a query or a form takes its repeated key;
                                       ?page= and ?per_page= only on a route whose handler answers a store.Page
                                       (400 out of range)
  8. validate it with route rules   → 422 with every failing field
  9. call the handler               → (result, error); a write handler checks If-Match and If-None-Match against
                                       the resource it read with r.CheckPrecondition (412, conditional.go),
                                       alone among the conditional writes of the resource (write_lock.go, `Config.WriteLocker`)
 10. write the result (response.go) → a *Response as it says (orbel.Created: 201 + Location; a Set-Cookie makes
                                       it no-store), 204 for nil, 200 otherwise, in {"data": ...}; a value that
                                       JSON cannot encode is a logged 500; a 200 to a GET has an ETag and answers
                                       304 to a matching If-None-Match; a JSON or text body of 1 KB or more is
                                       gzipped by Accept-Encoding
Any error                           → application/problem+json (response.go), Cache-Control: no-store on a 401
```

## Packages

| Package | Files | What it does |
| --- | --- | --- |
| `orbel` | `orbel.go`, `config.go`, `config_database.go`, `serve.go`, `hosts.go`, `router.go`, `match.go`, `tree.go`, `request.go`, `handler.go`, `typed.go`, `input.go`, `bind.go`, `bind_scalar.go`, `upload.go`, `mcp.go`, `mcp_call.go`, `response.go`, `middleware.go`, `cors.go`, `requestid.go`, `accesslog.go`, `openapi.go`, `returns.go`, `jsonschema.go`, `docs.go`, `deprecation.go`, `session.go`, `session_rotate.go`, `throttle.go`, `conditional.go`, `write_lock.go`, `headers.go`, `gzip.go`, `method.go`, `proxy.go` + `docs/` | The app and its configuration read once from `.env` (`LoadConfig`), serving it with timeouts and a graceful stop, the routes of each version, the request given to handlers, the dispatch, the JSON or multipart input bound to its struct by reflection, uploads, the routes as MCP tools on `/mcp`, the JSON responses, the middlewares and CORS, the request id and log, the OpenAPI document and `/docs`, deprecated versions, Bearer sessions, rate limit by client IP behind trusted proxies; `docs/` holds the page of `/docs` |
| `internal/mcp` | `mcp.go` | JSON-RPC of the Model Context Protocol: `initialize`, `ping`, `tools/list`, `tools/call` |
| `problem` | `problem.go` | `*problem.Error`: an HTTP status, a detail, extensions and headers |
| `failure` | `failure.go` | The errors of a business rule, without HTTP: `Refused`, which the API answers with 409, and `NotFound`, with 404, their message as the detail |
| `internal/validation` | `validation.go`, `field.go`, `types.go`, `check.go`, `schema.go`, `file.go` | Compiles the rules of an input struct from its types and `validate` tags into a typed `Field` per field, once (a wrong rule, argument or kind panics at start), validates a body or a query string, and maps a field to JSON Schema and back (`Schema`, `FromSchema`) for the OpenAPI document, the MCP tools and `make api`; `store` reads the unique rule of a seeded row |
| `store` | `storage.go`, `table.go`, `sql.go`, `sql_order.go`, `dialect.go`, `conflict.go`, `json_unique.go`, `transaction.go`, `json_transaction.go`, `store.go`, `query.go`, `page.go`, `seed.go`, `seed_unique.go`, `fake.go` | Tables as JSON files in `storage/data` or in the database (`STORAGE_DRIVER=database`), `Table[T]` with its filters and `SortBy`, `Storage.Transaction` and `Table.Lock`, `ErrConflict` on a constraint or a unique column of a JSON table, `ErrFull` past the 8 MiB of its file, pages, seeds that check the unique fields of their rows, and fake values |
| `nullable` | `nullable.go` | `Value[T]`, a field of an update that a PATCH sets, clears with null or leaves as it is |
| `database` | `database.go`, `dialect.go`, `migrate.go`, `migrate_status.go`, `migrate_sqlite.go`, `migrate_lock.go`, `migrate_claim.go`, `new_migration.go` | Opens `DATABASE_URL` with `database/sql` and gives its `Dialect` (SQLite, PostgreSQL, MySQL), the foreign keys of SQLite on; applies `database/migrations/*.sql` on one connection, each file once when two runs meet, refusing on SQLite a file that leaves more rows without their parent row, and creates the next one (`NewMigration`) |
| `cache` | `cache.go` | Values kept for a while in `storage/cache`, one JSON file per key; `Remember` |
| `config` | `env.go` | Reads `.env`; the process environment wins |
| `internal/atomicfile` | `atomicfile.go` | Writes a file whole through a flushed temporary file and a rename, for the cache and the JSON tables |
| `internal/noun` | `noun.go` | The plural and the singular of an English noun, for table names and `make` |
| `internal/jsonconv` | `jsonconv.go` | Turns a value into another through their JSON: a row into its model, and a field of an input whose type decodes itself; names a field as encoding/json does, for the binding, the schemas, the rules and the seeds |
| `internal/strictlint` | `strictlint.go`, `walker.go`, `names.go`, `directives.go`, `files.go`, `layers.go`, `storage.go` | Checks the limits of AGENTS.md that golangci-lint does not: nesting of every block, parameters of constructors, vague names, linter directives, generated files, files that the build leaves out or checks as an older Go, code in C or assembly, imports between the layers of a domain, and the storage outside their infrastructure. Its test fails on any finding; `orbel check` runs it on a project |
| `orbeltest` | `orbeltest.go` | Requests without a server; the response gives its status, headers and body |
| `console` | `console.go`, `output.go`, `inspect.go`, `gosource.go`, `check.go`, `strict.go`, `packages.go`, `folders.go`, `ai.go`, `migrate.go`, `mcp.go`, `project.go`, `make_resource.go`, `make_api.go`, `make_api_schema.go`, `version.go`, `commands.go` + `stubs/`, `golangci.yml`, `testdata/bypasses/` | The project command: `about`, `ai install`, `list`, `routes`, `openapi`, `cache clear`, `db seed`, `up`, `down`, `logs`, `migrate`, `migrate status`, `make migration`, `make resource`, `make api`, `mcp`, `check`, `serve`, `version new`, `version deprecate`, with `-json`; `output.go` renders the result of a command as text or JSON and its error on the standard error; `gosource.go` changes the Go files of the project through their syntax tree; `packages.go` and `folders.go` find the packages that the build uses and the `main` packages that `./...` leaves out; `golangci.yml` holds the lint rules of `orbel check`, which `scripts/rules.sh` runs on the code of `testdata/bypasses/` that a project would hide |

The nested module `servers/` holds the tests that need a PostgreSQL or MySQL server (`DATABASE_URL`), with their
drivers, so that the core keeps no dependency on them. The CI job `Database servers` runs them.

## Extension points

- **A validation rule**: a kind or a format goes in its table of `internal/validation/field.go` (`kindRules`,
  `formatRules`), with its check and message in `check.go` and its JSON Schema in `schema.go`; another rule is a
  field of `Field`, read in `set` and checked in `messages`. Then a case in `internal/validation/*_test.go`.
- **An error**: the refusal of a business rule is a `failure.Refused` of the domain, which `response.go` answers with
  409 (`failure.NotFound` with 404); a handler or a package of the core returns `problem.New(status, detail)`; never
  write a response by hand.
- **A middleware**: a standard `func(next http.Handler) http.Handler`, registered with `app.Use(...)`. To stop
  a request, write a problem document (`application/problem+json`); a shared middleware goes in `middleware.go`.
  It runs again for each tool call of `POST /mcp`, in the context of the `/mcp` request: one that must act once
  per client request marks that context, as `Throttle` does. One that guards a path compares `r.URL.Path`, the path
  that the router matches: `r.RequestURI` and `r.URL.EscapedPath()` can still be the path as sent.
- **A command**: add it to a list of `console/commands.go`, named by its words (`make resource`), with
  `needsApp` when it reads the API (the others run without `.env`), `tool` to give it to `orbel mcp`, its flags
  besides `-json`, and a test in `console/console_test.go`. Flags come before the arguments, as the `flag`
  package reads them. Its run returns a result (a struct with json tags and a `text()`) and an error, never
  prints: the console writes the result as text or JSON, the error on the standard error (or as
  `{"error": ...}` with `-json`), and exits with 0, 1, or 2 for a `usage(...)` error. A change to a Go file of the
  project goes through `goSource`, at a node of its syntax tree.
