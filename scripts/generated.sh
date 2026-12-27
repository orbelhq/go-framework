#!/bin/sh
# Checks that the code of orbel make resource, make api and make seed follows the lint rules that orbel check runs,
# console/golangci.yml, up to the longest name of a model.
set -eu

core=$(pwd)
project=$(mktemp -d)
trap 'rm -rf "$project"' EXIT

cp -R console/testdata/generated/. "$project"
cp go.sum "$project"
cp go.mod "$project"

cd "$project"
# go mod edit quotes a path that has a space.
go mod edit -module=shop -require=github.com/orbelhq/go-framework/v3@v3.0.0 \
	-replace="github.com/orbelhq/go-framework/v3=$core"
go run ./cmd/orbel make resource EnterpriseCustomerSite name:string mail:email link:url code:uuid day:date \
	seen_at:datetime stock:integer price:number live:boolean
go run ./cmd/orbel make resource Tag name:string
go run ./cmd/orbel make api openapi.json
go run ./cmd/orbel make seed enterprise_customer_sites
go run ./cmd/orbel make seed tags
go run ./cmd/orbel db seed
# A domain that is gone breaks the project, and go generate writes its file again.
rm -r internal/orders tests/feature/orders bootstrap/domains_gen.go
go generate ./...
golangci-lint run --config=/dev/stdin < "$core/console/golangci.yml"
go test ./...
