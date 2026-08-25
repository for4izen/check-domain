.PHONY: all build run test clean docker-up docker-down migrate

# Go variables
BINARY_API=bin/domain-api
BINARY_WORKER=bin/domain-worker
BINARY_SCHEDULER=bin/domain-scheduler
BINARY_MIGRATE=bin/domain-migrate

all: test build

build:
	@echo "Building binaries..."
	@mkdir -p bin
	go build -o $(BINARY_API) ./cmd/api
	go build -o $(BINARY_WORKER) ./cmd/worker
	go build -o $(BINARY_SCHEDULER) ./cmd/scheduler
	go build -o $(BINARY_MIGRATE) ./cmd/migrate

test:
	@echo "Running unit and integration tests..."
	go test -v -race ./...

migrate:
	@echo "Running database migrations..."
	go run ./cmd/migrate

seed:
	@echo "Seeding initial domains..."
	go run ./cmd/seed

api:
	go run ./cmd/api

worker:
	go run ./cmd/worker

scheduler:
	go run ./cmd/scheduler

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f

clean:
	rm -rf bin/
