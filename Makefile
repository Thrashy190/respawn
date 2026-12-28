VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)

# Settings for development; the - keeps make going when there is no .env.
-include .env
export

# The Docker that the docker command uses, rootless included
DOCKER_HOST ?= $(shell docker context inspect -f '{{.Endpoints.docker.Host}}' 2>/dev/null)

RESPAWN_TEST_DATABASE_URL ?= $(DATABASE_URL)

.PHONY: build run db psql test check

build:
	go build -trimpath -ldflags "-X main.version=$(VERSION)" -o bin/respawn ./cmd/respawn

run: build db
	./bin/respawn serve

db:
	docker compose up -d --wait db

psql: db
	docker compose exec db psql -U respawn

test: db
	go test ./...

check: test
	go vet ./...
	@test -z "$$(gofmt -l cmd internal)" || { echo "run: gofmt -w cmd internal"; exit 1; }
