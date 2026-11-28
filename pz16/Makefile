.PHONY: up down test tc
up:
	docker compose up -d --wait
down:
	docker compose down
test:
	DB_DSN=postgres://course:local-demo@127.0.0.1:$${PG_PORT:-54321}/notes_test?sslmode=disable go test -race -count=1 -v ./integration/...
tc:
	INTEGRATION_MODE=testcontainers go test -race -count=1 -v ./integration/...

