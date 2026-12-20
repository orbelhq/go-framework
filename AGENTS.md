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
- `cache`, `config`, `data`, `mcp` and `validation` depend only on `problem` and the standard library, `database` only
  on `config`; the root package `orbel`
  ties them together, and `console` and `orbeltest` build on it.
- golangci-lint (`.golangci.yml`) enforces the limits: functions ≤ 30 lines, files ≤ 300 lines, ≤ 4 parameters,
  cyclomatic complexity ≤ 10, cognitive complexity ≤ 15, nesting ≤ 3, lines ≤ 120 characters, no duplicated block,
  gosec. Never add `//nolint`.
- A blank line before every `if`, loop, `return` and `defer` that follows another statement.
- Statement coverage stays at 90 % at least (`Coverage` job).
- Every behaviour change has a test. The HTTP behaviour is the same as the PHP core: same paths, statuses,
  bodies and messages. The code is not: it follows the conventions of Go (structs with tags rather than maps,
  explicit dependencies, the names of the Go ecosystem), never a port of the PHP code or of its names.
- An error that reaches the client is a `*problem.Error` and renders as RFC 9457.
- Code, comments and messages in English. Commits follow Conventional Commits.
- A pull request holds exactly one commit: squash before pushing for review (the `Single commit` check enforces it).
- Fixes and features go to the default branch `0.x`; breaking changes to `main` once 1.0 is out.
