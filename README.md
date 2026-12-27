<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/art/orbel-logotype-reverse.svg">
    <img src=".github/art/orbel-logotype.svg" alt="Orbel" width="260">
  </picture>
</p>

<p align="center"><strong>Production APIs, domain by domain.</strong></p>

<p align="center">
  <a href="https://github.com/orbelhq/go-framework/actions/workflows/ci.yml"><img src="https://github.com/orbelhq/go-framework/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/orbelhq/go-framework/v3"><img src="https://pkg.go.dev/badge/github.com/orbelhq/go-framework/v3.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License"></a>
</p>

## About Orbel

> **Note:** This repository holds the core of Orbel for Go. To build an API, start from the skeleton,
> [orbelhq/go](https://github.com/orbelhq/go).

Orbel is an open source framework for JSON APIs that are built to run in production. Each business domain
is one folder with a file per role, and `orbel check` holds each file to its role.

You write one line per endpoint and a typed handler; Orbel validates the input, shapes the response, formats every
error and documents the route. An application answers JSON only; the one HTML page, `/docs`, is a
development tool, served in debug only. Orbel follows the same design in PHP, Go, Node.js and Rust, and keeps the
idioms of each language.

## Getting Started

Start a project from the skeleton, [orbelhq/go](https://github.com/orbelhq/go), with the
[orbel command](https://github.com/orbelhq/cli):

```bash
orbel new my-api --lang=go
cd my-api
orbel serve
```

Without the orbel command, run `git clone https://github.com/orbelhq/go my-api`, copy `.env.example` to `.env`, then
run `go run ./cmd/orbel serve`.

Your API answers on http://localhost:8000.

## A Quick Example

A route is one line of its domain, in `internal/users/routes.go`:

```go
orbel.Post("/users", handler.Create).Summary("Create a user"),
```

Its handler takes the struct of its input, validated before the call:

```go
type CreateParams struct {
	Email string `json:"email" validate:"required,email"`
	Name  string `json:"name" validate:"required,max=80"`
}
```

```go
func (h *Handler) Create(r *orbel.Request, in CreateParams) (orbel.Created[Response], error) {
	user, err := h.service.Create(r.Context(), in)

	return orbel.Created[Response]{Body: NewResponse(user)}, err
}
```

`POST /v1/users` answers `201` with `{"data": {...}}` and a `Location` header, an invalid body answers `422`
with every failing field, and an unknown id answers `404`, all as RFC 9457 problem details. A `GET` answers an
`ETag`: sent back in `If-Match` on a `PATCH` or a `DELETE` whose route says `.Precondition()`, it answers `412` when
someone changed the resource in between, so that no client overwrites a change it has not seen.

Orbel finds the domains itself: each folder of `internal/` whose `routes.go` has a `Routes` answers under `/v1`. The
`orbel make` commands and `go generate ./...` write their list in `bootstrap/domains_gen.go`, and `bootstrap/app.go`
holds what the project adds, such as the limit of each client and a second version:

```go
func configure(app *orbel.App) {
	app.Versions(2)
	app.Use(app.Throttle(60, time.Minute))
}
```

In version 2, a domain answers with its `RoutesV2`, or as in version 1 when it has none.

## Features

| Feature | What you get |
| --- | --- |
| [Routing](https://orbelhq.com/go/2.x/routing) and [versions](https://orbelhq.com/go/2.x/versioning) | Domains found in `internal/`, versions that repeat no code, groups with their guards, and deprecated versions |
| [Validation](https://orbelhq.com/go/2.x/validation) | Rules in the `validate` tags of the input, [uploaded files](https://orbelhq.com/go/2.x/uploads) included |
| [Database](https://orbelhq.com/go/2.x/database) | SQLite to start, PostgreSQL, MySQL or MariaDB with `DATABASE_URL`, with the same code; reads in a replica for a project that sets `DATABASE_READ_URL` |
| [Requests sent twice](https://orbelhq.com/go/2.x/idempotency) | `.Idempotent()`, experimental: one write per `Idempotency-Key`, whose answer is kept in the same transaction |
| [Sessions](https://orbelhq.com/go/2.x/sessions), [rate limiting](https://orbelhq.com/go/2.x/rate-limiting), [CORS](https://orbelhq.com/go/2.x/cors) | Bearer tokens stored as hashes, a limit per client, standard `net/http` middleware |
| [Cache](https://orbelhq.com/go/2.x/cache) | JSON entries in `storage/cache`, shared by every process of the API |
| [OpenAPI](https://orbelhq.com/go/2.x/openapi) | The OpenAPI 3.1 document built from the typed handlers, and a `/docs` page in debug |
| [MCP](https://orbelhq.com/go/2.x/mcp) | A development server for coding agents, and an endpoint that exposes your routes as tools |
| [Tests](https://orbelhq.com/go/2.x/testing) | The `orbeltest` package: requests without a server, a database of its own for each test |

2.0 changes how an application is written: [UPGRADE.md](UPGRADE.md) says how. Every release is listed in [CHANGELOG.md](CHANGELOG.md).

## Documentation

The guide is on [orbelhq.com](https://orbelhq.com/go/2.x/installation). Start with [your first
endpoint](https://orbelhq.com/go/2.x/first-endpoint), then read the page of each feature above.

## Requirements

Go 1.26.12 or later, on a 64-bit platform. Orbel uses the standard library only: the one other dependency is the driver
of your database, when you use one.

## Versions and Support

Orbel follows [Semantic Versioning](https://semver.org). The default branch `2.x` holds the current version and `main`
the next major one. The support policy is in [RELEASES.md](RELEASES.md), and the upgrade notes are in
[UPGRADE.md](UPGRADE.md).

## Contributing

Thank you for considering contributing to Orbel! The [contribution guide](CONTRIBUTING.md) explains how to set up the
project from your fork and send a change, and [ARCHITECTURE.md](ARCHITECTURE.md) shows where each feature lives.

Questions, bugs and ideas go to the [issues of php-framework](https://github.com/orbelhq/php-framework/issues),
whatever the language.

## Code of Conduct

To keep the Orbel community welcoming to all, please read and respect the
[Code of Conduct](https://github.com/orbelhq/.github/blob/main/CODE_OF_CONDUCT.md).

## Security Vulnerabilities

Please do not open a public issue for a security problem: follow the
[security policy](SECURITY.md).

## License

Orbel is open source software licensed under the [MIT license](LICENSE).
