# The verification of the core, the same on a laptop, in the git hooks and in CI: `make check` runs it all.

BASE ?= origin/main
GOVULNCHECK = go run golang.org/x/vuln/cmd/govulncheck@v1.11.0

.PHONY: check style vet guard lint modern vuln test platform cover hooks

check: style vet guard lint modern vuln test platform cover

style:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }

vet:
	go vet ./...
	cd servers && go vet ./...

guard:
	BASE=$(BASE) scripts/guard.sh

lint:
	scripts/lint.sh

modern:
	@test -z "$$(go fix -diff ./...)" || { go fix -diff ./...; exit 1; }
	@cd servers && test -z "$$(go fix -diff ./...)" || { go fix -diff ./...; exit 1; }

vuln:
	$(GOVULNCHECK) ./...
	cd servers && $(GOVULNCHECK) ./...

test:
	go test -race ./...

platform:
	@GOOS=linux GOARCH=386 go build ./store 2>&1 | grep -q 'strconv.IntSize - 64' \
		|| { echo "The build must stop on a 32-bit platform"; exit 1; }

cover:
	go test -coverpkg=./... -coverprofile=coverage.out ./...
	@awk 'NR > 1 { runs[$$1] += $$3 } END { for (b in runs) if (runs[b] == 0) { print "Not covered: " b; m = 1 } exit m }' coverage.out

hooks:
	git config core.hooksPath .githooks
