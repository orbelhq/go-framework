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
  `app.RateCounter` to a counter on a store the instances share.
- The commands are words: `make:resource` is `make resource`, `migrate:status` is `migrate status`, `db:seed`
  is `db seed`, and the others alike. Flags go before the arguments: `orbel make resource -json Product name:string`.
- `database.Create` is now `database.NewMigration`.
- `console.New`, `console.Console` and `console.Runner` are no longer exported: `console.Run` is the command.
- A table of a model ending in `y` after a consonant, or in `s`, `x`, `z`, `ch` or `sh`, takes the English plural:
  `Category` is `categories`, not `categorys`. Rename such a table in a migration.
