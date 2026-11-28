.PHONY: swagger lint run
SWAG ?= swag
CONVERT ?= ./node_modules/.bin/swagger2openapi
LINTER ?= ./node_modules/.bin/spectral
swagger:
	$(SWAG) init -d cmd/api,internal/http/handlers,internal/core -g main.go -o docs --outputTypes json,yaml
	mkdir -p api
	cp docs/swagger.yaml api/swagger.yaml
	$(CONVERT) -y -o api/openapi.yaml api/swagger.yaml
	cp api/openapi.yaml docs/openapi.yaml
lint:
	$(LINTER) lint --fail-severity warn api/swagger.yaml api/openapi.yaml
run:
	@test -n "$$NOTES_BEARER" || (echo "Set NOTES_BEARER first"; exit 1)
	go run ./cmd/api
