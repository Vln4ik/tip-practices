# ПЗ № 15. Unit-тесты на Go

Go 1.22+. `go test -race -v ./...` выполняет табличные тесты, проверки ошибок, panic, свойств и тесты сервиса со стабом. `go test -coverprofile=coverage.out ./...`, затем `go tool cover -func=coverage.out` и `go tool cover -html=coverage.out -o coverage.html`. Откройте coverage.html в браузере. `go test -run '^$' -bench . -benchmem -count=3 ./internal/mathx` измеряет Sum. Clip считает кодовые точки Unicode; целочисленное деление округляется к нулю.

