.PHONY: run build test

run:
	go run ./cmd/server

build:
	go build -trimpath -o ./bin/server$(shell go env GOEXE) ./cmd/server

test:
	go test -count=1 ./...
