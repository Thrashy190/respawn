VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)

.PHONY: build run test check

build:
	go build -trimpath -ldflags "-X main.version=$(VERSION)" -o bin/respawn ./cmd/respawn

run: build
	./bin/respawn serve

test:
	go test ./...

check: test
	go vet ./...
	@test -z "$$(gofmt -l cmd internal)" || { echo "run: gofmt -w cmd internal"; exit 1; }
