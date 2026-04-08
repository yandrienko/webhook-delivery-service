APP_NAME := webhooks
GOOSE := go run ./cmd/migrate
DATABASE_URL ?= postgres://webhooks:webhooks@localhost:5432/webhooks?sslmode=disable
MIGRATIONS_DIR ?= db/migrations

.PHONY: help
help:
	@printf "%s\n" \
		"make up              - build and start the full stack in Docker" \
		"make down            - stop the Docker stack" \
		"make restart         - restart the Docker stack" \
		"make logs            - tail Docker Compose logs" \
		"make run             - run the app locally" \
		"make build           - build the server binary" \
		"make test            - run unit tests" \
		"make race            - run tests with the race detector" \
		"make fmt             - format all Go files" \
		"make tidy            - tidy Go modules" \
		"make migrate-up      - apply goose migrations to DATABASE_URL" \
		"make migrate-down    - rollback one goose migration on DATABASE_URL" \
		"make migrate-status  - show goose migration status" \
		"make migrate-reset   - rollback all goose migrations on DATABASE_URL" \
		"make migrate-create NAME=add_something - create a new SQL migration"

.PHONY: up
up:
	docker compose up --build -d

.PHONY: down
down:
	docker compose down

.PHONY: restart
restart: down up

.PHONY: logs
logs:
	docker compose logs -f

.PHONY: run
run:
	go run ./cmd/server

.PHONY: build
build:
	go build -o ./bin/$(APP_NAME) ./cmd/server

.PHONY: test
test:
	go test ./...

.PHONY: race
race:
	go test -race ./...

.PHONY: fmt
fmt:
	gofmt -w $$(find . -name '*.go' -type f | sort)

.PHONY: tidy
tidy:
	go mod tidy

.PHONY: migrate-up
migrate-up:
	DATABASE_URL="$(DATABASE_URL)" MIGRATIONS_DIR="$(MIGRATIONS_DIR)" $(GOOSE) up

.PHONY: migrate-down
migrate-down:
	DATABASE_URL="$(DATABASE_URL)" MIGRATIONS_DIR="$(MIGRATIONS_DIR)" $(GOOSE) down

.PHONY: migrate-status
migrate-status:
	DATABASE_URL="$(DATABASE_URL)" MIGRATIONS_DIR="$(MIGRATIONS_DIR)" $(GOOSE) status

.PHONY: migrate-reset
migrate-reset:
	DATABASE_URL="$(DATABASE_URL)" MIGRATIONS_DIR="$(MIGRATIONS_DIR)" $(GOOSE) reset

.PHONY: migrate-create
migrate-create:
	@test -n "$(NAME)" || (echo "usage: make migrate-create NAME=add_something" && exit 1)
	MIGRATIONS_DIR="$(MIGRATIONS_DIR)" $(GOOSE) create $(NAME)
