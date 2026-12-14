.PHONY: run run-memory build test test-mongo lint docker-up docker-down

-include .env
export

run: ## Run against MongoDB (configure .env first)
	go run ./cmd/coingo

run-memory: ## Run without a database
	STORAGE=memory go run ./cmd/coingo

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/coingo ./cmd/coingo

test:
	go test -race ./...

test-mongo: ## Run tests including MongoDB integration (needs Docker)
	docker run -d --rm --name coingo-test-mongo -p 27099:27017 mongo:7
	sleep 3
	COINGO_TEST_MONGO_URI=mongodb://localhost:27099 go test -race -count=1 ./... ; status=$$? ; docker stop coingo-test-mongo ; exit $$status

lint:
	go vet ./...
	golangci-lint run

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down
