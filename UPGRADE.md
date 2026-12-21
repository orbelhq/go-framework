# Upgrade guide

Each version that requires a change in your code has a section here, newest first.
Patch releases never need one.

## From 0.11 to 0.12

Update the core in `go.mod` to `v0.12.0` (`go get github.com/orbelhq/go-framework@v0.12.0`), then:

- The session cookie is now `__Host-orbel_session`, and `orbel_session` is no longer read: browsers sign in again
  once. A client that reads or sets the cookie by name takes the new one.
- `validation` and `mcp` moved under `internal/`: a project that imported them uses the `validate` tags of its
  input struct and `Route.MCP()` instead.
- `Route.Describe()` returns a `Description` (`Summary`, `Handler`, `Rules`) instead of three values.
- `data.Table`, `data.Row` and `Storage.Table` are no longer exported: use `data.NewStore[T]`.
- `r.Session().Data["user_id"]` becomes a struct read with `r.Session().Decode(&account)`; `Sessions.Start` takes
  that struct.
- `app.Sessions.End(ctx, r.Session().Token)` becomes `app.Sessions.End(ctx, r.Session())`.
- `Throttle` counts in memory: each instance of the API counts on its own. Behind a load balancer, set
  `app.RateCounter` to a counter on a store the instances share. Its keys hold the IP address of each client, or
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
- `console.New`, `console.Console` and `console.Runner` are no longer exported: `console.Run` is the command.
- The console reads and writes inside the project folder only: the document of `orbel make api` and the file of
  `orbel openapi -output` are paths in the project, such as `docs/openapi.json`; an absolute path or a path with
  `..` is refused. Copy a document from elsewhere into the project first.
- A JSON table whose file holds a key that is not an id (`{"note": null}`) is an error, `is not a JSON table`,
  instead of a table that skips that key. Remove such keys from `storage/data/*.json`.
- `New` reports the first wrong setting of `.env` only: fix it, then start again to see the next one. The errors
  of `config.Env` start with `config:` instead of `orbel:`.
- The ETag of every response changes once (its JSON escapes `<`, `>` and `&` and ends without a newline): a client
  that kept an ETag gets one `412` on `If-Match`, then reads the resource again.
- `orbel make` and `orbel version` need the `go.mod` of the project instead of taking the module `app`.
- `Run` logs the message `serving` with the attributes `name` and `address`: a filter on `Serving` reads them.
- The core runs on Linux and macOS; Windows is not supported (develop in WSL or in Docker).
- A table of a model ending in `y` after a consonant, or in `s`, `x`, `z`, `ch` or `sh`, takes the English plural:
  `Category` is `categories`, not `categorys`. Rename such a table in a migration.
