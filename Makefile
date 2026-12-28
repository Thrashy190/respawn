# Respawn's common tasks. `make help` lists them.
VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)

# Settings for development. The first command writes .env from the example, with a password of its own.
-include .env
export

.env:
	@sed "s/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=$$(openssl rand -hex 24)/" .env.example > .env
	@printf '\n# Development apart from a Respawn deployed on the same machine\nCOMPOSE_PROJECT_NAME=respawn-dev\nRESPAWN_PORTS=25600-25609\n' >> .env

# The Postgres of docker-compose.yml, from this machine
RESPAWN_DB_PORT ?= 5434
DATABASE_URL ?= postgres://respawn:$(POSTGRES_PASSWORD)@localhost:$(RESPAWN_DB_PORT)/respawn?sslmode=disable

# The Docker that the docker command uses, rootless included
DOCKER_HOST ?= $(shell docker context inspect -f '{{.Endpoints.docker.Host}}' 2>/dev/null)

RESPAWN_TEST_DATABASE_URL ?= $(DATABASE_URL)

# npm from this machine or, without Node, from its Docker image
NPM ?= $(shell command -v npm || echo docker run --rm -v "$(CURDIR)/web:/web" -w /web node:26-bookworm-slim npm)
WEB_SOURCES := $(shell find web/src web/public -type f) web/index.html web/vite.config.ts web/tsconfig.json web/package-lock.json
GO_DIRS := cmd internal web/embed.go

.PHONY: help build web web-dev run router user db psql test webcheck check vuln docker playit

help: ## Show this help
	@grep -E '^[a-z-]+:.*## ' $(firstword $(MAKEFILE_LIST)) | awk -F':.*## ' '{printf "  make %-9s %s\n", $$1, $$2}'

web/node_modules/.package-lock.json: web/package-lock.json
	cd web && $(NPM) ci

web/dist/index.html: web/node_modules/.package-lock.json $(WEB_SOURCES)
	cd web && $(NPM) run build

web: web/dist/index.html ## Build the web app into web/dist

web-dev: web/node_modules/.package-lock.json ## Web app with hot reload on :5173 (needs Node, and make run in another terminal)
	cd web && npm run dev

build: web ## Build bin/respawn, with the web app inside
	go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/respawn ./cmd/respawn

run: build db ## Start Respawn on http://127.0.0.1:8080
	./bin/respawn serve

router: build ## Start the router, for RESPAWN_DOMAIN (in another terminal than make run)
	./bin/respawn router

user: build db ## Manage accounts: make user ARGS="add ana" (or list, password ana, delete ana)
	@./bin/respawn user $(ARGS)

db: ## Start only Postgres
	docker compose up -d --wait db

psql: db ## Open the database
	docker compose exec db psql -U respawn

test: db ## Run the Go tests
	go test ./...

webcheck: web/node_modules/.package-lock.json ## Check the web app's types and run its tests
	cd web && $(NPM) run check

check: test webcheck ## Everything CI checks: run it before a commit
	go vet ./...
	@test -z "$$(gofmt -l $(GO_DIRS))" || { echo "run: gofmt -w $(GO_DIRS)"; exit 1; }

vuln: web/node_modules/.package-lock.json ## Known vulnerabilities the code can reach (needs the internet)
	go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...
	cd web && $(NPM) audit --omit=dev --audit-level=high

docker: ## Build the Docker image as respawn:local
	docker build -t respawn:local --build-arg VERSION=$(VERSION) .

playit: ## Start the playit.gg agent, with PLAYIT_SECRET_KEY from .env
	docker compose --profile playit up -d playit
