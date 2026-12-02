# ПЗ № 10. JWT, RBAC и ABAC

Go 1.22+. Задайте DEMO_PASSWORD (8–72 байта) и выполните `go run ./cmd/server`. Учебные профили admin@example.com и user@example.com получают роли admin и user. Используйте POST /api/v1/login с email/password. Ответ содержит access, его совместимый псевдоним token и refresh. В Authorization передавайте `Bearer <access>`. GET /api/v1/me доступен обеим ролям, /api/v1/admin/stats — администратору. /api/v1/users/{id} проверяет принадлежность по sub. POST /api/v1/refresh принимает JSON с полем refresh и однократно меняет пару. Сроки JWT_TTL=15m и JWT_REFRESH_TTL=168h. APP_PORT по умолчанию 8080; APP_ADDR переопределяет адрес.

В режиме RS256 две пары RSA-2048 находятся в памяти. SIGHUP процессу исполняемого сервера переводит подпись на новый kid, предыдущий проверочный ключ остаётся доступным. Для повторяемой ротации соберите `go build -o server ./cmd/server` и запустите сервер как отдельный процесс. Следующую ротацию планируют с учётом срока старых refresh. При перезапуске новый sid завершает все учебные сессии. HS256 задаётся через JWT_ALG=HS256 и JWT_SECRET не короче 32 байт. Лимит входа — пять запросов за пять минут по IP. Логи содержат путь, метод, статус и длительность. `go test -race ./...` проверяет сроки, ротацию и однократность обмена.

## Структура

- `cmd/server` загружает конфигурацию и соединяет компоненты приложения.
- `internal/platform/config` читает переменные окружения, `internal/platform/jwt` подписывает и проверяет JWT.
- `internal/repo/user_mem.go` хранит два учебных профиля и bcrypt-хэши в памяти.
- `internal/core/service.go` проверяет учётные данные и выдаёт пару токенов.
- `internal/http/router.go` регистрирует маршруты chi. В `internal/http/middleware` AuthN помещает проверенный профиль в контекст, AuthZ проверяет роль, а OwnerOrAdmin проверяет владельца ресурса.

## Проверка через curl

В соседнем терминале используйте то же учебное значение DEMO_PASSWORD. Примеры рассчитаны на свежее окно лимита. Пара создаётся отдельно для каждой роли.

~~~sh
base=http://127.0.0.1:8080/api/v1
login() {
  jq -nc --arg e "$1" --arg p "$DEMO_PASSWORD" '{email:$e,password:$p}' |
    curl -fsS -H 'Content-Type: application/json' --data-binary @- "$base/login"
}
admin=$(login admin@example.com)
user=$(login user@example.com)
A=$(printf '%s' "$admin" | jq -r .access)
U=$(printf '%s' "$user" | jq -r .access)
curl -i -H "Authorization: Bearer $A" "$base/me"
curl -i -H "Authorization: Bearer $A" "$base/admin/stats"
curl -i -H "Authorization: Bearer $U" "$base/admin/stats"
curl -i -H "Authorization: Bearer $U" "$base/users/2"
next=$(printf '%s' "$user" | jq '{refresh}' | curl -fsS -H 'Content-Type: application/json' --data-binary @- "$base/refresh")
printf '%s' "$next" | jq '{access_chars:(.access|length),refresh_chars:(.refresh|length)}'
~~~

После обмена повторное использование прежнего refresh возвращает 401. Действующие access-токены проверяются до exp при наличии их ключа.
