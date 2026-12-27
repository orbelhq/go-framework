# AGENTS.md — Orbel Go core

The single source of rules for every agent and every human. `CLAUDE.md`, `.github/copilot-instructions.md` and
`.cursor/rules/project.mdc` only point here.

This is the core of the Orbel framework for Go (module `github.com/orbelhq/go-framework/v3`, root package `orbel`).
Application code never lives here: it lives in a project started from the skeleton `orbelhq/go`.

## Verify

| Task | Command |
| --- | --- |
| Everything, before declaring a task done | `make check` |
| Format | `gofmt -w .` |
| Install the git hooks (pre-commit: fast checks; pre-push: `make check`) | `make hooks` |

`make check` runs `style vet guard lint modern vuln test platform cover`; CI runs the same targets. golangci-lint
v2.16 must be installed. A task is finished only when `make check` passes; a step you could not run is reported
as not run, with its cause, never as passed. The tests need a umask that leaves a bit to the group or the others,
such as 022: they compare the modes of the generated sources with those of an editor.

## Limits (blocking)

| Rule | Limit | Checked by |
| --- | --- | --- |
| Cyclomatic complexity of a function | 5 | golangci-lint `cyclop` |
| Statements in a function | 12 | golangci-lint `funlen` |
| Lines of a function, beside its comments and the `orbel.Routes{...}` that it returns, unless a function literal is in this list | 20 | `internal/strictlint` |
| Nesting of blocks (`if`, `for`, `range`, `switch`, `select`), function literals included | 2 | `internal/strictlint` |
| Parameters of a function or a constructor, beside the receiver and a leading `context.Context`. A constructor that only returns `T{...}` with each parameter in a field carries data, and has no limit; one that returns `&T{...}`, or that takes a pointer, a function, an interface or a channel, receives dependencies, and has it | 3 | `internal/strictlint` |
| Vague names (`data`, `item(s)`, `temp`, `tmp`, `helper(s)`, `manager(s)`, `util(s)`, `foo`, `bar`, `baz`), as a whole name, whatever its case: `OrderItem` says its role | 0 | `internal/strictlint` |
| Uses of a file of a domain against its role: SQL and tables outside its service, or what leads to them, HTTP in its service, the handler of another domain | 0 | `internal/strictlint` |
| Go packages of the module of a project out of `bootstrap/`, `bootstrap/middleware/`, `cmd/`, `database/`, `internal/` and `tests/` | 0 | `orbel check` |
| Linter directives (`//nolint` and `// nolint`, `//lint:ignore`, `revive:disable`, `//gocognit:ignore`, the nosec marker and `//gosec:disable` of gosec, `//line`), and generated markers | 0 | `internal/strictlint` |
| Files that the build of the platform leaves out (build constraint, name prefix or suffix) or checks as an older Go (`//go:build go1.21`), code in C, C++, Objective-C, Fortran, SWIG or assembly, and `.syso` objects, in a package | 0 | `internal/strictlint` |
| Lines of a file / characters of a line | 300 / 120 | golangci-lint `revive`, `lll` |
| Tokens of a duplicated block | 150 | golangci-lint `dupl` |

The limits hold for tests too: `make lint` and the test of `internal/strictlint` fail on any issue. An `else if`
continues its `if` and does not nest.

## Never (blocking: `make check`)

- Add `//nolint` (or `// nolint`), `#nosec`, `//gosec:disable`, `//lint:ignore` or `//lint:file-ignore`,
  `revive:disable`, `//gocognit:ignore` or a `//line` directive, a generated marker, a build constraint that leaves
  the file out of the build or sets a version of Go, code in C, C++, Objective-C, Fortran, SWIG or assembly or a
  `.syso` object in a package, an exclusion to `.golangci.yml` or to `console/golangci.yml`, or raise a limit.
- Add a `t.Skip` (only a test that needs a non-root user skips as root).
- Write code whose only purpose is to quiet a linter (such as a `filepath.Clean` before a read): fix the cause.

## Never (review)

These cannot be checked by a tool; the reviewer refuses the pull request.

- Claim a file, symbol, API, CVE, metric or command you did not observe in the repository or a real tool output.
- Weaken, delete or mock away a test so that it passes, or remove a security or quality requirement to simplify.
- Keep dead code, an unreachable branch, an unused export or commented-out code (`deadcode -test ./...` finds some).
- Add a speculative abstraction, a factory, an empty layer, an interface with one implementation, or a feature that
  the task did not ask for.

## Parity

The cores of all languages share one design: the same responsibilities, modules and boundaries, the same names for
the same concepts, the same behaviour, a public API in the same spirit. [The table of the cores](https://github.com/orbelhq/.github/blob/main/parity/cores.md)
says where each one keeps each concept.

- A version differs only where an idiom, the official tools or the style guide of its language require it; the table
  names that reason (`idiom:`). Any other difference is a drift to fix (`gap:`), never a choice.
- A new module, or a new role for one, enters the table first. Blocking, in CI (`Parity`): a file that no concept
  holds, or a file of the table that is missing. In review: behaviour, names and public API, which no tool compares.
- Share the concept, write native Go: never translate the code of another core.

## Architecture

- Standard library only in the code. The one dependency of `go.mod`, `modernc.org/sqlite`, is imported by tests
  only; `servers/` is a module of its own for the tests against PostgreSQL and MySQL.
- No global mutable state: everything hangs off `*orbel.App`.
- Each package is a module with one role. `cache`, `config`, `database`, `domain`, `nullable`, `problem`, `store` and
  the packages of `internal/` never import the root package `orbel`, which ties them together; `console` and
  `orbeltest` build on it. `graph_test.go` declares what each package uses, and fails on any other import out of the tests. [ARCHITECTURE.md](ARCHITECTURE.md) describes the request flow and the extension points: read
  it before a change and update it when a package or an extension point changes.
- In an application, a domain is a flat folder with a file per role: routes, handler, params, response, service and
  model. `make resource` writes this layout, and `internal/strictlint` holds each file to its role: only the service
  uses the storage, only the handler HTTP, and another domain goes through the service. A rich domain may be written in
  the layers `domain`, which is pure, `application`, `infrastructure` and `interfaces`, bound by its `module.go`.
  `bootstrap/app.go` holds what the project adds to Orbel, and `bootstrap/domains_gen.go` its domains: `internal/domains`
  writes it from the folders of `internal/`, on the cases of `internal/domains/testdata/domains.json`, which are those
  of every language ([contract](https://github.com/orbelhq/.github/blob/main/contract/domains.json)).
- Export only what a project uses; the rest goes under `internal/`. An exported name changes in a major version only
  ([RELEASES.md](RELEASES.md)); a change that breaks code is listed in [UPGRADE.md](UPGRADE.md).

## Code

- Go idioms first: errors are values, checked where they happen and returned at once, never carried forward. Split
  a function by what it decides (a table, a predicate, a step with a name), never into one-call wrappers.
- A blank line before every `if`, loop, `return` and `defer` that follows another statement, except the `if` that
  checks what the statement just above it returned (`if err != nil`, `if !ok`): it sits right under it.
- Names say the role: `pending`, `sessionToken`, `routesByShape`, never a vague word.
- Comments: a doc comment on every exported name, in one or two sentences that say what the code cannot. No comment
  that repeats the code.
- Critical paths (routing, parsing, binding, middleware, serialization) keep the best complexity: no allocation per
  request that a precomputation removes, no quadratic loop. State the complexity in the doc comment when it matters.
- Security by default: limits on every size read from a client, no client value in a path, a query or a header
  without validation, errors that reach the client are a `*problem.Error` (RFC 9457), or an
  error of `domain` for a business rule, and never leak internals.
- `go fix -diff ./...` prints nothing: the code uses the current forms of Go.
- Every statement is covered (`make cover`) by behaviour tests, without exclusion. Unreachable code is dead or badly
  shaped: remove or reshape it. A system failure is reached through what the code already takes (a `net.Listener`,
  a `context.Context`, a `*sql.DB`, a folder that is a file), never through a hook added for tests.
- The `Mutation` workflow (Gremlins, Mondays) lists living mutants: a living mutant is a test that checks nothing.

## Contract

- The wire contract is shared by every core and owned by none: statuses, headers, the problem+json and
  `{data, meta}` shapes and the security defaults follow the RFCs.
- The code is native Go: the style of the API, the spelling of names, validation, error handling. The reference of a
  behaviour is the standard, never another core.
- Code, comments and messages in English. Commits follow Conventional Commits; a pull request holds exactly one
  commit (the `Single commit` check). Fixes and features go to `2.x`; breaking changes to `main`.

## Before you hand back

1. Reread your diff: over-engineering, dead code, useless comments, vague names.
2. Check the parity: a change of a module, a concept or a behaviour matches the other cores and their table, or a
   named idiom explains the difference.
3. Run `make check` and read its whole output.
4. Fix each failure at its cause, without disabling a rule or changing a test to pass.
5. Report facts: what you verified, what failed, and what you could not run, with the reason.
