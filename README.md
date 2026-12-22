<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/art/orbel-logotype-reverse.svg">
    <img src=".github/art/orbel-logotype.svg" alt="Orbel" width="260">
  </picture>
</p>

<p align="center"><strong>Ship APIs at the speed of thought.</strong></p>

<p align="center">
  <a href="https://github.com/orbelhq/go-framework/actions/workflows/ci.yml"><img src="https://github.com/orbelhq/go-framework/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/orbelhq/go-framework"><img src="https://pkg.go.dev/badge/github.com/orbelhq/go-framework.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License"></a>
</p>

## About

This is the core of Orbel for Go, the module `github.com/orbelhq/go-framework`: a lightweight, open source
framework for building JSON APIs, with the standard library only. You write one line per endpoint and a short
handler; the framework validates the input, shapes the response and formats every error.

The documentation is on [orbelhq.com](https://orbelhq.com/go/1.x/installation).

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

## A Quick Example

A route is one line in the file of its domain, `routes/users.go`:

```go
orbel.Post(r, "/users", user.Create).Summary("Create a user")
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
with every failing field, and an unknown id answers `404`, all as RFC 9457 problem details. A `GET` answers an
`ETag`: sent back in `If-Match` on a `PATCH`, `PUT` or `DELETE` whose handler calls `r.CheckPrecondition` with the
resource it read, it answers `412` when someone changed the resource in between, so that no client overwrites a
change it has not seen.

## Features

| Feature | What you get |
| --- | --- |
| [Routing](https://orbelhq.com/go/1.x/routing) and [versions](https://orbelhq.com/go/1.x/versioning) | One routes file per version, served under its own prefix, and deprecated versions |
| [Validation](https://orbelhq.com/go/1.x/validation) | Rules in the `validate` tags of the input, [uploaded files](https://orbelhq.com/go/1.x/uploads) included |
| [Database](https://orbelhq.com/go/1.x/database) | JSON files to start, then SQLite, PostgreSQL or MySQL from `.env`, with the same code |
| [Sessions](https://orbelhq.com/go/1.x/sessions), [rate limiting](https://orbelhq.com/go/1.x/rate-limiting), [CORS](https://orbelhq.com/go/1.x/cors) | Bearer tokens stored as hashes, a limit per client, standard `net/http` middleware |
| [Cache](https://orbelhq.com/go/1.x/cache) | JSON entries in `storage/cache`, shared by every process of the API |
| [OpenAPI](https://orbelhq.com/go/1.x/openapi) | The OpenAPI 3.1 document built from the typed handlers, and a `/docs` page in debug |
| [MCP](https://orbelhq.com/go/1.x/mcp) | A development server for coding agents, and an endpoint that exposes your routes as tools |
| [Tests](https://orbelhq.com/go/1.x/testing) | The `orbeltest` package: requests without a server, an empty storage for each test |

Every release is listed in [CHANGELOG.md](CHANGELOG.md).

## Requirements

Go 1.26.12 or later (the first 1.26 release without a known vulnerability of the standard library), on a 64-bit platform (amd64, arm64…): a table keeps the integers of the database as an int of 64 bits, so the build stops on a 32-bit one. No other dependency, except the driver of your database when you use one.

## Versions and Support

Orbel follows Semantic Versioning. The default branch `1.x` holds the current version and `main` the next major
one. The support policy is in [RELEASES.md](RELEASES.md); upgrade notes are in [UPGRADE.md](UPGRADE.md).

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md). The code map is in [ARCHITECTURE.md](ARCHITECTURE.md).

## Code of Conduct

Please read and respect the [Code of Conduct](https://github.com/orbelhq/.github/blob/main/CODE_OF_CONDUCT.md).

## Security Vulnerabilities

Please do not open a public issue for a security problem: follow [SECURITY.md](SECURITY.md).

## License

MIT, see [LICENSE](LICENSE).
