# Architecture

## Request flow

```text
net/http → App.ServeHTTP (handler.go)
  1. GET /health                    → 200 {"data": {"status": "ok"}}
  2. Accept-Version: 1              → /users becomes /v1/users
  3. match the route                → 404, 405 with Allow, OPTIONS 204 with Allow, HEAD runs GET
  4. read the input                 → query string (GET, HEAD) or JSON body (400, 413, 415)
  5. validate it with route rules   → 422 with every failing field
  6. call the handler               → (result, error)
  7. write the result               → 204 for nil, 201 + Location for a POST, 200 otherwise, in {"data": ...}
Any error                           → application/problem+json (response.go)
```

## Packages

| Package | Files | What it does |
| --- | --- | --- |
| `orbel` | `orbel.go`, `router.go`, `request.go`, `handler.go`, `response.go` | The app, the routes of each version, the request given to handlers, the dispatch and the JSON responses |
| `problem` | `problem.go` | `*problem.Error`: an HTTP status, a detail, extensions and headers |
| `validation` | `validation.go`, `rule.go` | Parses `"required\|string\|max:80"`, validates a body or a query string |
| `data` | `storage.go`, `table.go`, `repository.go`, `page.go` | JSON tables in `storage/data`, `Repository[T]`, pages |
| `config` | `env.go` | Reads `.env`; the process environment wins |
| `orbeltest` | `orbeltest.go` | Requests without a server and chained assertions |
| `console` | `console.go`, `check.go` | The project command: `list`, `routes`, `check`, `serve`, with `--json` |

## Extension points

- **A validation rule**: add its name to `names` in `validation/rule.go`, its check to `passes` (or `Check`) and
  its message to `message`, then a case in `validation/validation_test.go`.
- **An error**: return `problem.New(status, detail)` from a handler or a package; never write a response by hand.
- **A command**: add it to `commands()` in `console/console.go` with a test in `console/console_test.go`. It
  prints JSON with `--json` and returns 0, 1 or 2.
