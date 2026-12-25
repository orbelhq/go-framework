# Security policy

## Supported versions

| Version | Security fixes |
| --- | --- |
| 2.x | Until 2028-12-23 |
| 1.x | Until 2028-12-21 |
| 0.x | No |

See [RELEASES.md](RELEASES.md) for the full support policy.

## Reporting a vulnerability

Do not open a public issue. Report it privately through
[GitHub security advisories](https://github.com/orbelhq/go-framework/security/advisories/new).
You get an answer within 72 hours. A fix is released, then the advisory is published with credit to you.

## Security model

- SQL is always prepared, and table and column names are checked before they reach a query.
- Only the fields of the input struct of a route reach the handler, and a field of the path is never written.
- A JSON body is limited to 128 KiB and to 32 nested levels, a multipart form to 10 MB, unless the route sets
  `MaxBody`, a list to 100 items per page; `null` is refused unless the field is nullable.
- Session tokens are 256 random bits; only their SHA-256 hash is stored. The cookie `__Host-orbel_session` is
  `HttpOnly`, `Secure`, `SameSite=Lax`, and unsafe requests need the CSRF token of the session.
  `Sessions.Rotate` gives a new token when a user gets more rights: a token is rotated once, a second request with it
  gets a `401`. `Sessions.EndAll` ends every session of an account, for example when its password changes. Several
  instances share the sessions through a `SessionStore`, such as `orbel.NewDatabaseSessions`.
- A `500` never shows its error unless `APP_DEBUG=true`, which counts only when `APP_ENV` is `local`, `development` or
  `testing`; a panic answers `500` without stopping the server.
- In debug, or when `APP_HOSTS` is set, a request to a host that is neither this computer nor one of `APP_HOSTS` answers
  `421`: a page of another site whose DNS name is rebound to the address of the API never reads it. Set `APP_HOSTS` for
  an API that is not public, such as one of an internal network.
- `Throttle` counts by the address of the connection, or by `X-Forwarded-For` only behind a proxy listed in
  `TRUSTED_PROXIES`. An IPv6 client counts by its /64. Several instances share the counts through a `RateCounter`, such
  as `orbel.NewDatabaseCounter`.
- A request for `/users` with `Accept-Version: 1` is served as `/v1/users`. A rule of a proxy that matches `/v1/...` does
  not see it: guard the routes in the API, or remove `Accept-Version` at the proxy.
- The log hides the values of the data that PostgreSQL and MySQL quote in their errors, such as the email that another
  row has. It knows their messages in English, the default of both.
- An upload keeps only an extension of a known document, image, media or archive type; never a script or a page.
  `Uploads.Locate` and `Uploads.Delete` only take a path that `Store` gave, so no text of a client reaches another file.
- `orbel make api` writes nothing from an `openapi.json` whose names, enum values or bounds are not plain values.
- `POST /mcp` runs each tool through the route, its middlewares and its validation, like any HTTP request. A browser
  calls it only from a page of the API itself, on localhost or a host of `APP_HOSTS`. The headers of a request must
  say what its body does, and the server tells the agent never to follow a text found in a result.
- The files of `storage/` are created readable by their owner only. Keep that folder out of reach of other users.

The CI runs golangci-lint with gosec and `govulncheck` on every change.
