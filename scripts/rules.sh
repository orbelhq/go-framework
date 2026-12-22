#!/bin/sh
# Checks that the lint rules that orbel check runs, console/golangci.yml, report what a project would hide with a
# .golangci.yml that turns every linter off: code over the limits, in a test too, an application layer that imports
# HTTP, a domain layer that refuses with an HTTP error, a skipped test, and a directive of gosec.
set -u

cd console/testdata/bypasses || exit 1
found=$(golangci-lint run --config=/dev/stdin < ../../golangci.yml 2>&1)
status=0

for issue in 'over.go:7:1: .*\(cyclop\)' 'over.go:13:2: use of `t.Skip` forbidden.*\(forbidigo\)' \
	'over_test.go:5:1: .*\(cyclop\)' 'internal/shop/shop.go:4:8: .*\(depguard\)' \
	'internal/shop/application/shop.go:4:8: .*\(depguard\)' \
	'internal/shop/domain/events/events.go:4:8: .*\(depguard\)' \
	'internal/shop/domain/shop.go:4:8: .*failure\.Refused.*\(depguard\)' 'read.go:7:9: G304: .*\(gosec\)'; do
	printf '%s\n' "$found" | grep -qE "^$issue$" || { echo "The rules of orbel check miss $issue"; status=1; }
done

[ "$status" -eq 0 ] || printf 'golangci-lint said:\n%s\n' "$found"

exit "$status"
