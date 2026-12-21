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

# A line added to strict-pending.txt is refused, unless git sees its file as the rename of a file the list held.
if git cat-file -e "$base:strict-pending.txt" 2>/dev/null; then
	diff=$(git diff --unified=0 "$base" -- strict-pending.txt)
	renames=$(git diff --name-status -M "$base" | awk '$1 ~ /^R/ { print $2 " " $3 }')
	added=$(printf '%s\n' "$diff" | awk -v renames="$renames" '
		BEGIN { n = split(renames, pairs, "\n"); for (i = 1; i <= n; i++) { split(pairs[i], p, " "); from[p[2]] = p[1] } }
		/^-[^-#]/ { removed[substr($0, 2)] = 1 }
		/^\+[^+#]/ { added[substr($0, 2)] = 1 }
		END { for (path in added) if (!((path in from) && (from[path] in removed))) print path }')
	[ -z "$added" ] || { printf 'strict-pending.txt only shrinks; added:\n%s\n' "$added"; status=1; }
fi

skips=$(git diff --unified=0 "$base" -- '*_test.go' | grep -E '^\+.*\.Skip(f|Now)?\(' || true)

if [ -n "$skips" ]; then
	printf 'A new skipped test needs a human review (only a test that needs a non-root user may skip):\n%s\n' "$skips"
	status=1
fi

exit "$status"
