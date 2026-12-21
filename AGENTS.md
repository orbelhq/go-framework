# AGENTS.md — Orbel Go core

The single source of rules for every agent and every human. `CLAUDE.md`, `.github/copilot-instructions.md` and
`.cursor/rules/project.mdc` only point here.

This is the core of the Orbel framework for Go (module `github.com/orbelhq/go-framework`, root package `orbel`).
Application code never lives here: it lives in a project started from the skeleton `orbelhq/go`.

## Verify

| Task | Command |
| --- | --- |
| Everything, before declaring a task done | `make check` |
| Format | `gofmt -w .` |
| Install the git hooks (pre-commit: fast checks; pre-push: `make check`) | `make hooks` |

`make check` runs `style vet guard lint modern vuln test cover`; CI runs the same targets. golangci-lint v2.16 must
be installed. A task is finished only when `make check` passes; a step you could not run is reported as not run,
with its cause, never as passed.

## Limits (blocking)

| Rule | Limit | Checked by |
| --- | --- | --- |
| Cyclomatic complexity of a function | 3 | golangci-lint `cyclop` |
| Statements in a function | 8 | golangci-lint `funlen` |
| Lines of a function | 20 | golangci-lint `funlen` |
| Nesting of blocks (`if`, `for`, `range`, `switch`, `select`), function literals included | 1 | `internal/strictlint` |
| Parameters of a constructor (`New`, `Newf`, `NewX`, `newX`) | 2 | `internal/strictlint` |
| Vague names (`data`, `item(s)`, `temp`, `tmp`, `helper(s)`, `manager(s)`, `util(s)`, `foo`, `bar`, `baz`), as a whole name or a word of one | 0 | `internal/strictlint` |
| Parameters of any function, plus a leading `context.Context` | 4 | golangci-lint `revive` |
| Lines of a file / characters of a line | 300 / 120 | golangci-lint `revive`, `lll` |

The limits hold for tests too. `strict-pending.txt` lists the files written before these limits: `make lint` and the
test of `internal/strictlint` fail on any issue in a file it does not list. Remove a file from the list once it
passes; never add one. An `else if` continues its `if` and does not nest.

## Never (blocking: `make guard`)

- Add `//nolint`, `#nosec`, `//lint:ignore` or `revive:disable`, an exclusion to `.golangci.yml`, or raise a limit.
- Add a line to `strict-pending.txt`, or a `t.Skip` (only a test that needs a non-root user skips as root).
- Write code whose only purpose is to quiet a linter (such as a `filepath.Clean` before a read): fix the cause.

## Never (review)

These cannot be checked by a tool; the reviewer refuses the pull request.

- Claim a file, symbol, API, CVE, metric or command you did not observe in the repository or a real tool output.
- Weaken, delete or mock away a test so that it passes, or remove a security or quality requirement to simplify.
- Keep dead code, an unreachable branch, an unused export or commented-out code (`deadcode -test ./...` finds some).
- Add a speculative abstraction, a factory, an empty layer, an interface with one implementation, or a feature that
  the task did not ask for.

## Architecture

- Standard library only in the code. The one dependency of `go.mod`, `modernc.org/sqlite`, is imported by tests
  only; `servers/` is a module of its own for the tests against PostgreSQL and MySQL.
- No global mutable state: everything hangs off `*orbel.App`.
- Each package is a module whose exported names are its façade. `cache`, `config`, `database`, `store`,
  `internal/mcp` and `internal/validation` depend only on `problem`, `internal/` helpers (`atomicfile`, `jsonconv`,
  `noun`) and the standard library; the root package `orbel` ties them together; `console` and `orbeltest` build on
  it. [ARCHITECTURE.md](ARCHITECTURE.md) describes the request flow and the extension points: read it before a
  change and update it when a package or an extension point changes.
- Export only what a project uses; the rest goes under `internal/`. A break before 1.0 is listed in
  [UPGRADE.md](UPGRADE.md); from 1.0 an exported name cannot change before 2.0 ([RELEASES.md](RELEASES.md)).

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
  without validation, errors that reach the client are a `*problem.Error` (RFC 9457) and never leak internals.
- `go fix -diff ./...` prints nothing: the code uses the current forms of Go.
- Every statement is covered (`make cover`) by behaviour tests, without exclusion. Unreachable code is dead or badly
  shaped: remove or reshape it. A system failure is reached through what the code already takes (a `net.Listener`,
  a `context.Context`, a `*sql.DB`, a folder that is a file), never through a hook added for tests.
- The `Mutation` workflow (Gremlins, Mondays) lists living mutants: a living mutant is a test that checks nothing.

## Contract

- The wire contract is shared by every core and owned by none: statuses, headers, the problem+json and
  `{data, meta}` shapes and the security defaults follow the RFCs.
- Everything else is native Go: API, names, CLI, validation syntax, error handling. Never port code from another core
  or cite it as a reference.
- Code, comments and messages in English. Commits follow Conventional Commits; a pull request holds exactly one
  commit (the `Single commit` check). Fixes and features go to `0.x`; breaking changes to `main` once 1.0 is out.

## Before you hand back

1. Reread your diff: over-engineering, dead code, useless comments, vague names.
2. Run `make check` and read its whole output.
3. Fix each failure at its cause, without disabling a rule or changing a test to pass.
4. Report facts: what you verified, what failed, and what you could not run, with the reason.
