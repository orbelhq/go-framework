# Release and support policy

Orbel follows [Semantic Versioning 2.0](https://semver.org). The core (`github.com/orbelhq/go-framework`) and the
skeleton (`orbelhq/go`) share the same major and minor numbers: the skeleton 0.12 requires the core v0.12.

## Version numbers

| Change | Before 1.0 | From 1.0 |
| --- | --- | --- |
| Patch (`0.12.1`, `1.2.3`) | Bug and security fixes only, never a breaking change | Same |
| Minor (`0.13.0`, `1.3.0`) | New features; may break, every break is listed in `UPGRADE.md` | New features, no breaking change |
| Major (`2.0.0`) | — | Breaking changes, in a new module path `github.com/orbelhq/go-framework/v2` |

From 1.0, the exported API is stable: no exported name, signature or behaviour of a minor or patch release breaks
code that compiles against an earlier 1.x. Packages under `internal/` are not part of the API.

Every release is a Git tag `vX.Y.Z` with its GitHub release; the Go module proxy serves it on the first
`go get`.

## Branches

| Branch | Role | Receives |
| --- | --- | --- |
| `1.x` (default from 1.0) | The current version: every 1.x release is tagged from it | Features, fixes, deprecations |
| `main` | The next major version (`2.x-dev`) | Breaking changes planned for the next major |
| `0.x` | The 0.x versions, default until 1.0, then no longer supported | Nothing after 1.0 |

The previous major branch keeps receiving bug and security fixes for its support period, and every fix is carried
to the newer branches and `main` without a merge commit, so the history stays linear.

## Support

| Line | Bug fixes | Security fixes |
| --- | --- | --- |
| 0.x | Until 1.0 | Until 1.0 |
| 1.x | 18 months after 1.0 | 2 years after 1.0 |
| Each next major | 18 months | 2 years |

The supported Go versions of a release are those tested in its CI matrix (1.26 and 1.27 today).

## Deprecations

1. An exported name or behaviour is deprecated in a minor release, never removed in it.
2. The deprecated name keeps working; its doc comment starts a paragraph with `Deprecated:` and names the
   replacement, which `go vet`, gopls and pkg.go.dev show.
3. The deprecation is listed in `CHANGELOG.md` and in the `UPGRADE.md` of the next major.
4. It is removed in the next major (in the next minor while Orbel is in 0.x).

## Changelog and upgrade notes

- Commits follow [Conventional Commits](https://www.conventionalcommits.org); a breaking change adds `!` (`feat!:`).
- `CHANGELOG.md` follows [Keep a Changelog](https://keepachangelog.com).
- `UPGRADE.md` lists, for each version that breaks something, what to change and how.

## Branch protection

`.github/rulesets/` holds the GitHub rulesets of the repository (Settings > Rules > Rulesets > Import a ruleset):
`branches.json` protects the default branch, `main` and every `N.x` branch; `tags.json` protects the `v*` tags.

## Releasing

1. The CI is green on the branch.
2. Move the `Unreleased` section of `CHANGELOG.md` under the new version and date, and set `orbel.Version`.
3. Merge that pull request, then publish a GitHub release with a new tag `vX.Y.Z` on the merged commit. The
   "Release notes" workflow copies the version's section of `CHANGELOG.md` into the release.
4. Release the skeleton with the same version once its `go.mod` requires the new core.
