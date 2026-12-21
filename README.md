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

## Getting Started

Start a project from the skeleton, [orbelhq/go](https://github.com/orbelhq/go), with the
[orbel command](https://github.com/orbelhq/cli):

```bash
orbel new my-api --lang=go
cd my-api
orbel serve
```

Without the orbel command, `git clone https://github.com/orbelhq/go my-api`, then `go run ./cmd/orbel serve`.

A route is one line in `routes/users.go`, with the struct of its input:

```go
r.Post("/users", user.Create).
	Summary("Create a user").
	Input(users.CreateParams{})
```

```go
type CreateParams struct {
	Email string `json:"email" validate:"required,email,unique=users"`
	Name  string `json:"name" validate:"required,max=80"`
}
```

and its handler returns a response:

```go
func (h *Handler) Create(r *orbel.Request) (any, error) {
	user, err := h.users.Create(r.Context(), orbel.Input[CreateParams](r))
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

## Requirements

Go 1.26.12 or later (the first 1.26 release without a known vulnerability of the standard library). No other dependency, except the driver of your database when you use one.

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md). The code map is in [ARCHITECTURE.md](ARCHITECTURE.md).

## License

MIT, see [LICENSE](LICENSE).
