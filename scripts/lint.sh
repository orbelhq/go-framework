#!/bin/sh
# Runs golangci-lint on both modules and fails on any issue in a file that strict-pending.txt does not list. The
# files listed there wait for the strict refactoring: their issues are counted, not hidden, and the list only
# shrinks (scripts/guard.sh fails when it grows).
set -u

pending=$(grep -vE '^(#|$)' strict-pending.txt 2>/dev/null || true)
report=$(golangci-lint run --issues-exit-code=0 --show-stats=false --output.text.print-issued-lines=false) || exit 1
servers=$(cd servers && golangci-lint run --issues-exit-code=0 --show-stats=false \
	--output.text.print-issued-lines=false) || exit 1
issues=$(printf '%s\n%s\n' "$report" "$servers" | grep -E '^[^ ]+\.go:[0-9]+' || true)
blocking=$(printf '%s\n' "$issues" | awk -v pending="$pending" '
	BEGIN { n = split(pending, files, "\n"); for (i = 1; i <= n; i++) waiting[files[i]] = 1 }
	$0 != "" { split($0, position, ":"); if (!(position[1] in waiting)) print }')
count=$(printf '%s\n' "$issues" | grep -c . || true)

echo "golangci-lint: $count issues in all, $(printf '%s\n' "$blocking" | grep -c . || true) outside strict-pending.txt"

if [ -n "$blocking" ]; then
	printf '%s\n' "$blocking"
	exit 1
fi
