# AGENTS.md — Orbel Go core

This is the core of the Orbel framework for Go (module `github.com/orbelhq/go-framework`, root package
`orbel`). Application code never lives here: it lives in a project started from `orbelhq/go`.

## Commands

| Task | Command |
| --- | --- |
| Format | `gofmt -w .` |
| Verify | `test -z "$(gofmt -l .)" && go vet ./... && golangci-lint run && go test ./...` |
| Coverage | `go test -coverpkg=./... -coverprofile=coverage.out ./... && go tool cover -func=coverage.out` |

A task is finished only when every verification passes.

## Layout

[ARCHITECTURE.md](ARCHITECTURE.md) describes the request flow, each package and where to add a validation rule,
an error or a command. Read it before a change and update it when a package or an extension point changes.

## Rules

- Standard library only in the code. The one dependency of `go.mod`, `modernc.org/sqlite`, is imported by tests
  only, to test the SQL storage on a real database; the project imports the driver it uses.
- No global mutable state: everything hangs off `*orbel.App`.
- `cache`, `config`, `data`, `database`, `internal/mcp` and `internal/validation` depend only on `problem`, the
  helpers of `internal/` (`atomicfile`, `jsonconv`, `noun`) and the standard library;
  the root package `orbel` ties them together, and `console` and `orbeltest` build on it.
- golangci-lint (`.golangci.yml`) enforces the limits: functions ≤ 30 lines, files ≤ 300 lines, ≤ 4 parameters,
  cyclomatic complexity ≤ 10, cognitive complexity ≤ 15, nesting ≤ 3, lines ≤ 120 characters, no duplicated block,
  gosec, depguard (no `net/http/httptest` outside the tests and `orbeltest`), errorlint, noctx, modernize,
  usestdlibvars, on both modules (the root and `servers/`). Never add `//nolint`, `#nosec` or an exclusion to
  `.golangci.yml`, and never write code whose only purpose is to quiet a linter (such as a `filepath.Clean` before a
  read): fix what the finding points at.
- `go fix -diff ./...` prints nothing: the code uses the current forms of Go.
- A blank line before every `if`, loop, `return` and `defer` that follows another statement, except the `if` that
  checks what the statement just above it returned (`if err != nil`, `if !ok`, `if errors.Is(err, ...)`,
  `if value == ""`): it sits right under that statement. An error is checked where it happens and returned at once;
  a function never carries an error forward to check it later.
- Every statement is covered (`Coverage` job), with real behaviour tests and no exclusion. Code that no test can
  reach is dead or badly shaped: remove it or reshape it. A system failure is reached through what the code already
  takes (a `net.Listener`, a `context.Context`, a `*sql.DB`, a folder that is a file), never through a hook added
  for the tests. A test that needs a non-root user skips as root; CI runs as non-root.
- The `Mutation` workflow runs Gremlins every Monday and lists the mutants the tests let live
  (`go run github.com/go-gremlins/gremlins/cmd/gremlins@v0.9.2 unleash .`). A living mutant means a test that does
  not check the result: assert it. The workflow informs and blocks no pull request.
- Every behaviour change has a test.
- The wire contract is shared and owned by no core: statuses, headers, the problem+json and {data, meta} shapes
  and the security defaults follow the RFCs; a divergence there is a bug in whichever core breaks the standard.
- Everything else is native: API design, names, CLI, validation syntax, error handling, runtime model, `detail`
  wording and debug output follow the conventions of Go.
- Never port from another core or cite it as a reference: design each feature from the standard and the idioms of
  Go, and test it against the standard.
- An error that reaches the client is a `*problem.Error` and renders as RFC 9457.
- Code, comments and messages in English. Commits follow Conventional Commits.
- A pull request holds exactly one commit: squash before pushing for review (the `Single commit` check enforces it).
- Fixes and features go to the default branch `0.x`; breaking changes to `main` once 1.0 is out.
- Export only what a project uses; the rest goes under `internal/`. From 1.0 an exported name cannot change
  before 2.0 ([RELEASES.md](RELEASES.md)); a break before 1.0 is listed in [UPGRADE.md](UPGRADE.md).
