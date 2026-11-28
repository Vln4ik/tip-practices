.PHONY: run build test

run:
	go run .

build:
	go build -trimpath -o bin/pz4-todo$(shell go env GOEXE) .

test:
	go test -count=1 ./...
