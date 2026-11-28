# ПЗ № 16. Интеграционные тесты Notes API

Go 1.26+ и Docker. `make up && make test` запускает Compose и проверки. `make down` останавливает стенд. `make tc` запускает те же проверки через testcontainers-go, который сам создаёт PostgreSQL 16 и удаляет контейнер. PG_PORT меняет опубликованный порт Compose (54321 по умолчанию). Для уже работающей тестовой БД передайте URL в DB_DSN. Без DB_DSN `go test -v ./integration/...` использует Testcontainers.

Для ручного старта задайте DB_DSN из Makefile и выполните `go run ./cmd/api`. APP_ADDR задаёт адрес. Маршруты `/notes` и `/notes/{id}` реализуют POST, GET, PATCH, DELETE. В списке поддержаны page, limit, q и X-Total-Count. Миграция создаёт таблицу, индекс и триггер updated_at. Каждый параллельный тест работает в собственной случайной схеме PostgreSQL, поднимает сервер httptest и вызывает его по TCP. В CI последовательно проверяются Compose и Testcontainers. Восстановление после ошибки транзакции и параллельные изменения отдельных полей проверяются отдельно.

