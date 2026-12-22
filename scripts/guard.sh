#!/bin/sh
# Fails when the code loosens a check instead of fixing it: an exclusion in .golangci.yml or in console/golangci.yml,
# the lint rules of orbel check, a limit above those of AGENTS.md, a linter of orbel check turned off, or a test
# skipped since the merge base with $BASE. No justification makes one acceptable. strictlint refuses the linter
# directives in Go files.
set -u

base=${BASE:-origin/1.x}
status=0
limits='- cyclop$
- dupl$
- funlen$
- lll$
max-complexity: 3$
threshold: 150$
lines: 20$
statements: 8$
line-length: 120$
max-issues-per-linter: 0$
max-same-issues: 0$'
rules="$limits
- depguard$
- forbidigo$
- gosec$
- revive$
nosec: true$
arguments: \\[5\\]$
- max: 300$"

# guard_config fails when the configuration holds an exclusion or misses one of the lines given.
guard_config() {
	exclusions=$(grep -nE '^[[:space:]]*(exclusions|exclude[a-z-]*|skip-files|skip-dirs|disable[a-z-]*):' "$1" || true)

	if [ -n "$exclusions" ]; then
		printf 'Exclusions are forbidden in %s:\n%s\n' "$1" "$exclusions"
		status=1
	fi

	while IFS= read -r limit; do
		grep -qE "^[[:space:]]+$limit" "$1" || { echo "The limit $limit is missing from $1"; status=1; }
	done <<LIMITS
$2
LIMITS
}

guard_config .golangci.yml "$limits"
guard_config console/golangci.yml "$rules"

for limit in 'maxDepth += 1$' 'maxConstructorParameters = 2$'; do
	grep -qE "^[[:space:]]+$limit" internal/strictlint/walker.go || { echo "The limit $limit is missing from strictlint"; status=1; }
done

skips=$(git diff --unified=0 "$base" -- '*_test.go' | grep -E '^\+.*\.Skip(f|Now)?\(' || true)

if [ -n "$skips" ]; then
	printf 'A new skipped test needs a human review (only a test that needs a non-root user may skip):\n%s\n' "$skips"
	status=1
fi

exit "$status"
