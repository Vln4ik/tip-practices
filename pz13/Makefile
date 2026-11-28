.PHONY: run bench profile
run:
	go run ./cmd/api
bench:
	go test -run '^$$' -bench . -benchmem -count=3 ./internal/work
profile:
	python3 scripts/profile.py

