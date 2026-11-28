# ПЗ № 9. Регистрация и вход

Нужны Go 1.22+ и PostgreSQL. Создайте учебную БД pz9, задайте `DB_DSN` (например `postgres://localhost/pz9?sslmode=disable` для локальной учётной записи), `BCRYPT_COST=12` и при желании `APP_ADDR=127.0.0.1:8080`. Из корня выполните `go run ./cmd/server`. Миграция в internal/repo/schema.sql применяется при запуске.

POST /auth/register и /auth/login принимают JSON с email и password. При регистрации нужно 8 или более символов и до 72 байт UTF-8. Адрес нормализуется. Успешная регистрация даёт 201, повторная — 409, вход — 200 либо 401. В ответе только ID и email. Лимит входа — пять запросов за пять минут с одного IP, затем 429 с Retry-After. `go test -race ./...` проверяет окно лимита. Для наглядной проверки используйте новую учебную запись.

Для готового стенда выполните docker compose up -d --wait. При стандартном PG_PORT значение DB_DSN — postgres://course:local-demo@127.0.0.1:54329/pz9?sslmode=disable. После занятия выполните docker compose down.

## Пример curl

На новом стенде задайте переменную PW с учебным паролем и выполните команды. jq безопасно создаёт JSON даже при наличии кавычек в значении.

~~~sh
URL=http://127.0.0.1:8080
REQ=$(jq -nc --arg p "$PW" '{email:"user@example.com",password:$p}')
curl -i -H 'Content-Type: application/json' -d "$REQ" "$URL/auth/register"
curl -i -H 'Content-Type: application/json' -d "$REQ" "$URL/auth/register"
curl -i -H 'Content-Type: application/json' -d "$REQ" "$URL/auth/login"
curl -i -H 'Content-Type: application/json' -d '{"email":"user@example.com","password":"wrong"}' "$URL/auth/login"
~~~
Ожидаемые статусы по порядку — 201, 409, 200, 401. Материал курса — [лекция об аутентификации и авторизации](https://online-edu.mirea.ru/pluginfile.php/1310580/mod_folder/content/0/%D0%9B%D0%B5%D0%BA%D1%86%D0%B8%D1%8F%205.docx?forcedownload=1).
