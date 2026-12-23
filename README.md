<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/art/orbel-logotype-reverse.svg">
    <img src=".github/art/orbel-logotype.svg" alt="Orbel" width="260">
  </picture>
</p>

<p align="center"><strong>Production APIs, domain by domain.</strong></p>

<p align="center">
  <a href="https://github.com/orbelhq/go-framework/actions/workflows/ci.yml"><img src="https://github.com/orbelhq/go-framework/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/orbelhq/go-framework"><img src="https://pkg.go.dev/badge/github.com/orbelhq/go-framework.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License"></a>
</p>

## About Orbel

> **Note:** This repository holds the core of Orbel for Go. To build an API, start from the skeleton,
> [orbelhq/go](https://github.com/orbelhq/go).

Orbel is an open source framework for JSON APIs that are built to run in production. Each business domain
is a module of its own, with a façade and four layers, and `orbel check` refuses the code that crosses them.

You write one line per endpoint and a typed handler; Orbel validates the input, shapes the response, formats every
error and documents the route. An application answers JSON only; the one HTML page, `/docs`, is a
development tool, served in debug only. Orbel follows the same design in PHP, Go, Node.js and Rust, and keeps the
idioms of each language.

## Getting Started

Start a project of Orbel 1 from the branch `1.x` of the skeleton, [orbelhq/go](https://github.com/orbelhq/go), and run
it with the [orbel command](https://github.com/orbelhq/cli):

```bash
git clone --branch=1.x https://github.com/orbelhq/go my-api
cd my-api
rm -rf .git && git init
cp .env.example .env
orbel serve
```

Without the orbel command, run `go run ./cmd/orbel serve`. `orbel new my-api --lang=go` starts a project of Orbel 2.

Your API answers on http://localhost:8000.

## A Quick Example

A route is one line in the file of its domain, `internal/users/interfaces/routes.go`:

```go
orbel.Post(r, "/users", h.Create).Summary("Create a user")
```

Its handler takes the struct of its input, validated before the call:

```go
type CreateParams struct {
	Email string `json:"email" validate:"required,email,unique=users"`
	Name  string `json:"name" validate:"required,max=80"`
}
```

```go
func (h *Handler) Create(r *orbel.Request, params CreateParams) (*orbel.Response, error) {
	user, err := h.users.Create(r.Context(), params)
	if err != nil {
		return nil, err
	}

	return orbel.Created(r.Location(user.ID), NewResponse(user)), nil
}
```

`POST /v1/users` answers `201` with `{"data": {...}}` and a `Location` header, an invalid body answers `422`
with every failing field, and an unknown id answers `404`, all as RFC 9457 problem details. A business rule refuses
with `failure.Refused("The user is already deactivated.")` in its model, which answers `409` with that detail, and
knows nothing of HTTP. A `GET` answers an
`ETag`: sent back in `If-Match` on a `PATCH`, `PUT` or `DELETE` whose handler calls `r.CheckPrecondition` with the
resource it read, it answers `412` when someone changed the resource in between, so that no client overwrites a
change it has not seen.

## Features

| Feature | What you get |
| --- | --- |
| [Routing](https://orbelhq.com/go/1.x/routing) and [versions](https://orbelhq.com/go/1.x/versioning) | One list of domains per version, served under its own prefix, and deprecated versions |
| [Validation](https://orbelhq.com/go/1.x/validation) | Rules in the `validate` tags of the input, [uploaded files](https://orbelhq.com/go/1.x/uploads) included |
| [Database](https://orbelhq.com/go/1.x/database) | JSON files to start, then SQLite, PostgreSQL or MySQL from `.env`, with the same code |
| [Sessions](https://orbelhq.com/go/1.x/sessions), [rate limiting](https://orbelhq.com/go/1.x/rate-limiting), [CORS](https://orbelhq.com/go/1.x/cors) | Bearer tokens stored as hashes, a limit per client, standard `net/http` middleware |
| [Cache](https://orbelhq.com/go/1.x/cache) | JSON entries in `storage/cache`, shared by every process of the API |
| [OpenAPI](https://orbelhq.com/go/1.x/openapi) | The OpenAPI 3.1 document built from the typed handlers, and a `/docs` page in debug |
| [MCP](https://orbelhq.com/go/1.x/mcp) | A development server for coding agents, and an endpoint that exposes your routes as tools |
| [Tests](https://orbelhq.com/go/1.x/testing) | The `orbeltest` package: requests without a server, an empty storage for each test |

Every release is listed in [CHANGELOG.md](CHANGELOG.md).

## Documentation

The guide is on [orbelhq.com](https://orbelhq.com/go/1.x/installation). Start with [your first
endpoint](https://orbelhq.com/go/1.x/first-endpoint), then read the page of each feature above.

## Requirements

Go 1.26.12 or later, on a 64-bit platform. Orbel uses the standard library only: the one other dependency is the driver
of your database, when you use one.

## Versions and Support

Orbel follows [Semantic Versioning](https://semver.org). The branch `1.x` holds Orbel 1, which receives bug
and security fixes for its support period, and the default branch `2.x` the current version. The support policy is in
[RELEASES.md](RELEASES.md), and the upgrade notes are in [UPGRADE.md](UPGRADE.md).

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
