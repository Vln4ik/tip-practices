# ПЗ № 9. Регистрация и вход

Сервис на Go 1.22+ регистрирует пользователей в PostgreSQL, хэширует пароли с bcrypt и проверяет пару email/пароль при входе. HTTP-маршруты регистрирует chi.

## Запуск

Выполните из папки проекта в Bash или Zsh. При стандартном порте Compose сервер БД доступен на `127.0.0.1:54329`. Миграция применяется при запуске API.

~~~sh
docker compose up -d --wait
export DB_DSN='postgres://course:local-demo@127.0.0.1:54329/pz9?sslmode=disable'
export BCRYPT_COST=12
export APP_ADDR=127.0.0.1:8080
go run ./cmd/api
~~~

Параметры читает `internal/platform/config/config.go`. В `internal/repo/postgres.go` открывается и проверяется пул, а `internal/repo/user_repo.go` выполняет миграцию и запросы пользователей.

Регистрация принимает пароль от восьми символов и до 72 байт UTF-8. Успех возвращает 201, повторный email — 409. Вход возвращает 200 или 401, после пяти попыток за пять минут с одного IP — 429 с заголовком `Retry-After`.

Команда `go test -race ./...` запускает тесты. После остановки API клавишами Ctrl+C выполните `docker compose down`.

## Пример curl

Во втором терминале задайте PW с учебным паролем и выполните команды с новой учётной записью. jq безопасно создаёт JSON даже при наличии кавычек в значении.

~~~sh
PW="$(openssl rand -hex 12)"
URL=http://127.0.0.1:8080
REQ=$(jq -nc --arg p "$PW" '{email:"user@example.com",password:$p}')
curl -i -H 'Content-Type: application/json' -d "$REQ" "$URL/auth/register"
curl -i -H 'Content-Type: application/json' -d "$REQ" "$URL/auth/register"
curl -i -H 'Content-Type: application/json' -d "$REQ" "$URL/auth/login"
curl -i -H 'Content-Type: application/json' -d '{"email":"user@example.com","password":"wrong"}' "$URL/auth/login"
~~~
Ожидаемые статусы по порядку — 201, 409, 200, 401. Материал курса — [лекция об аутентификации и авторизации](https://online-edu.mirea.ru/pluginfile.php/1310580/mod_folder/content/0/%D0%9B%D0%B5%D0%BA%D1%86%D0%B8%D1%8F%205.docx?forcedownload=1).
