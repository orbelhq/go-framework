#!/bin/sh
# Fails when the code silences or loosens a check instead of fixing it: a linter directive in a Go file, an
# exclusion in .golangci.yml, a limit above those of AGENTS.md, a file added to strict-pending.txt, or a test skipped
# since the merge base with $BASE. No justification makes one acceptable.
set -u

base=${BASE:-origin/0.x}
status=0
directives=$(grep -rnE --include='*.go' '//[[:space:]]*(nolint|lint:ignore|lint:file-ignore|revive:disable)|#nosec' . || true)

if [ -n "$directives" ]; then
	printf 'Linter directives are forbidden:\n%s\n' "$directives"
	status=1
fi

exclusions=$(grep -nE '^[[:space:]]*(exclusions|exclude[a-z-]*|skip-files|skip-dirs):' .golangci.yml || true)

if [ -n "$exclusions" ]; then
	printf 'Exclusions are forbidden in .golangci.yml:\n%s\n' "$exclusions"
	status=1
fi

for limit in 'max-complexity: 3$' 'lines: 20$' 'statements: 8$' 'line-length: 120$' 'max-issues-per-linter: 0$' \
	'max-same-issues: 0$'; do
	grep -qE "^[[:space:]]+$limit" .golangci.yml || { echo "The limit $limit is missing from .golangci.yml"; status=1; }
done

for limit in 'maxDepth += 1$' 'maxConstructorParameters = 2$'; do
	grep -qE "^[[:space:]]+$limit" internal/strictlint/walker.go || { echo "The limit $limit is missing from strictlint"; status=1; }
done

if git cat-file -e "$base:strict-pending.txt" 2>/dev/null; then
	added=$(git diff --unified=0 "$base" -- strict-pending.txt | grep -E '^\+[^+#]' || true)
	[ -z "$added" ] || { printf 'strict-pending.txt only shrinks; added:\n%s\n' "$added"; status=1; }
fi

skips=$(git diff --unified=0 "$base" -- '*_test.go' | grep -E '^\+.*\.Skip(f|Now)?\(' || true)

if [ -n "$skips" ]; then
	printf 'A new skipped test needs a human review (only a test that needs a non-root user may skip):\n%s\n' "$skips"
	status=1
fi

exit "$status"
