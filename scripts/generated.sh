#!/bin/sh
# Checks that the code of orbel make resource and make api follows the lint rules that orbel check runs,
# console/golangci.yml, up to the longest name of a model.
set -eu

core=$(pwd)
project=$(mktemp -d)
trap 'rm -rf "$project"' EXIT

cp -R console/testdata/generated/. "$project"
cp go.sum "$project"
{
	sed 's|^module .*|module shop|' go.mod
	printf '\nrequire github.com/orbelhq/go-framework/v3 v3.0.0\n'
	printf '\nreplace github.com/orbelhq/go-framework/v3 => %s\n' "$core"
} > "$project/go.mod"

cd "$project"
go run ./cmd/orbel make resource EnterpriseCustomerSite name:string mail:email link:url code:uuid day:date \
	seen_at:datetime stock:integer price:number live:boolean
go run ./cmd/orbel make resource Tag name:string
go run ./cmd/orbel make api openapi.json
golangci-lint run --config=/dev/stdin < "$core/console/golangci.yml"
go test ./...
