# Contributing to Orbel for Go

Thank you for helping. These rules keep the core small, predictable and easy for humans and AI agents to read.

## Your first contribution

You need no access to the organization: work on your own fork.

```bash
# 1. Fork orbelhq/go-framework on GitHub, then:
git clone https://github.com/<you>/go-framework.git && cd go-framework
git remote add upstream https://github.com/orbelhq/go-framework.git
git switch -c fix/route-slug upstream/0.x   # one branch per change, from the default branch

# 2. Install the git hooks once, work, then check
make hooks
make check

# 3. One commit, then open the pull request against 0.x
git commit -s -m "fix(router): accept dashes in slug parameters"
git push -u origin fix/route-slug
```

Keep your branch up to date with `git fetch upstream && git rebase upstream/0.x`, then
`git push --force-with-lease`. Never merge `0.x` into your branch.

## Before you code

- Read [ARCHITECTURE.md](ARCHITECTURE.md): it shows where each feature lives and how to extend it.
- Bug: open an issue with a failing example, or send a pull request with a failing test and its fix.
- New feature: open an issue titled `RFC: ...` first. Orbel behaves the same in PHP, Go and Rust, so describe how
  the feature reads in each language.

## Definition of done

- `make check` passes: every rule of [AGENTS.md](AGENTS.md), with no `//nolint` and no file added to
  `strict-pending.txt`.
- Tests cover the change, and every statement stays covered.
- `CHANGELOG.md` is updated under `Unreleased`.
- One commit, following [Conventional Commits](https://www.conventionalcommits.org/).
