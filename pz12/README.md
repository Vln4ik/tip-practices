# ПЗ № 12. Документация Notes API

Сервис заметок публикует Swagger UI и ReDoc. Для запуска нужны Go 1.22 или новее и Make. Команды ниже выполняются из папки проекта в двух терминалах с Bash или Zsh.

## Запуск

В первом терминале задайте учебный токен и запустите сервер. Оставьте его работающим.

~~~sh
export NOTES_BEARER="$(openssl rand -hex 32)"
printf '%s\n' "$NOTES_BEARER"
make run
~~~

По умолчанию сервер слушает `127.0.0.1:8080`. Откройте [Swagger UI](http://127.0.0.1:8080/docs) или [ReDoc](http://127.0.0.1:8080/redoc). JS и CSS входят в проект. В Swagger UI нажмите **Authorize**, затем введите слово `Bearer`, пробел и выведенный учебный токен.

## Пример запроса

Во втором терминале введите тот же токен в приглашении `read`. Команда `curl` создаёт заметку. Ожидаемый результат — HTTP 201 и заголовок `Location` с адресом новой записи.

~~~sh
printf 'Учебный токен: '
read -r NOTES_BEARER
curl -i http://127.0.0.1:8080/api/v1/notes \
  -H "Authorization: Bearer $NOTES_BEARER" \
  -H 'Content-Type: application/json' \
  --data '{"title":"Первый пример"}'

curl -i http://127.0.0.1:8080/api/v1/notes
~~~

Список принимает `page` от 1 до 1 000 000 и `limit` от 1 до 100. За пределами этих диапазонов сервис возвращает 400. Чтение открыто. Для POST, PATCH и DELETE нужен заголовок `Authorization`. Адрес прослушивания меняется через `APP_ADDR`.

## Обновление документации

Готовые спецификации находятся в [api/swagger.yaml](api/swagger.yaml) и [api/openapi.yaml](api/openapi.yaml). После изменения аннотаций обработчиков выполните команды ниже. Для этого нужны Node.js, npm и генератор swag.

~~~sh
go install github.com/swaggo/swag/cmd/swag@v1.16.6
export PATH="$(go env GOPATH)/bin:$PATH"
npm ci
make swagger
make lint
go test -race ./...
~~~

Версии и лицензии компонентов интерфейса приведены в [docs/static/THIRD-PARTY.txt](docs/static/THIRD-PARTY.txt).
