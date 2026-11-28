# ПЗ № 8. REST API заметок на MongoDB

Сервис на Go создаёт и читает BSON-документы в коллекции notes, частично изменяет и удаляет их. Он поддерживает уникальные заголовки, полнотекстовый поиск, TTL, пагинацию по смещению и курсору, а также статистику по содержимому.

## Быстрый запуск

Потребуются Go 1.21 или новее, Docker с Docker Compose и curl или Postman. В примерах ниже jq извлекает созданный ID. MongoDB 7 и mongosh входят в образ mongo:7. Выполните команды из корня проекта.

~~~sh
cp .env.example .env
docker compose up -d --wait
docker compose ps
go run ./cmd/api
~~~

В PowerShell первая команда — `Copy-Item .env.example .env`. Обычный `docker compose up -d` тоже запускает БД. Дождитесь статуса healthy перед запуском Go. При старте API загружает .env, проверяет MongoDB командой ping и создаёт индексы. Переменные, уже заданные в окружении, имеют приоритет.

В примере база называется pz8, API доступен на http://127.0.0.1:8080, MongoDB — на 127.0.0.1:27017. Учебная пара доступа из .env.example относится к этому локальному экземпляру. При смене порта или учётных данных согласуйте MONGO_PORT, MONGO_USER, MONGO_PASSWORD и MONGO_URI. Если MongoDB уже запущена отдельно, задайте MONGO_URI, MONGO_DB и HTTP_ADDR для своего экземпляра.

## Пять операций через curl

Откройте второй терминал в корне проекта. Этот пример рассчитан на базу, в которой заголовок First note свободен. Примеры запроса и частичного обновления находятся в examples/create.json и examples/patch.json.

~~~sh
base=http://127.0.0.1:8080/api/v1/notes
curl -sS http://127.0.0.1:8080/health
note=$(curl -fsS -H "Content-Type: application/json" --data-binary @examples/create.json "$base")
echo "$note"
id=$(echo "$note" | jq -r .id)
curl -i "$base?limit=5&skip=0&q=first"
curl -i "$base/$id"
curl -i -X PATCH -H "Content-Type: application/json" --data-binary @examples/patch.json "$base/$id"
curl -i -X DELETE "$base/$id"
curl -i "$base/$id"
~~~

В PowerShell тот же цикл выполняется встроенными командами.

~~~powershell
$base = 'http://127.0.0.1:8080/api/v1/notes'
$note = Invoke-RestMethod -Method Post -Uri $base -ContentType 'application/json' -InFile examples/create.json
$note
Invoke-RestMethod -Uri "$($base)?limit=5&skip=0&q=first"
Invoke-RestMethod -Uri "$base/$($note.id)"
Invoke-RestMethod -Method Patch -Uri "$base/$($note.id)" -ContentType 'application/json' -InFile examples/patch.json
(Invoke-WebRequest -Method Delete -Uri "$base/$($note.id)").StatusCode
~~~

| Запрос | Успешный ответ |
| --- | --- |
| POST /api/v1/notes | 201, заметка с 24-значным hex-ID и заголовок Location. |
| GET /api/v1/notes | 200, массив заметок. При отсутствии результатов возвращается []. |
| GET /api/v1/notes/{id} | 200, заметка с title, content, createdAt, updatedAt и ID. |
| PATCH /api/v1/notes/{id} | 200, документ после обновления. Для examples/patch.json содержимое станет Updated content, а заголовок и createdAt сохранятся. |
| DELETE /api/v1/notes/{id} | 204 с пустым телом. При последующем GET возвращается 404. |

Title обязателен, пробелы по краям заголовка убираются. Content можно очистить пустой строкой. Имя заголовка уникально для коллекции, сравнение точное с учётом регистра. Невалидный ObjectID и отсутствующий документ дают 404. Дубликат заголовка при POST или PATCH даёт 409. Некорректный JSON, неверный тип или пустой PATCH дают 400. Ошибки операций содержат поле error.

## Четыре задания со звёздочкой

**Текстовый поиск.** Параметр q ищет слова в title через текстовый индекс и $text/$search. Запрос q=FIRST находит First note независимо от регистра. Выбран язык none для совместной работы с русскими и английскими заголовками без стемминга. Поиск по части слова не предусмотрен текстовым индексом.

**TTL.** Необязательное expiresAt принимает дату RFC 3339 с часовым поясом. Поле хранится как BSON Date. Индекс expiresAt с expireAfterSeconds=0 передаёт удаление фоновому монитору MongoDB. Между моментом expiresAt и удалением возможна задержка. Пропущенное поле в PATCH сохраняет срок, а явный null отменяет его. Заметки без expiresAt сохраняются.

~~~json
{"title":"Напоминание","content":"Временная заметка","expiresAt":"2030-01-01T12:00:00Z"}
~~~

**Пагинация.** По умолчанию limit=20 и skip=0, допустимы limit от 1 до 200. Некорректный limit получает значение 20, отрицательный или нечисловой skip — 0. При смещении выдача сортируется по createdAt и затем по _id, оба по убыванию. Параметр after включает режим курсора с сортировкой по _id по убыванию. Начните с пустого after, затем подставьте X-Next-Cursor из заголовка ответа. На последней странице заголовок отсутствует. Следующая страница содержит записи с _id строго меньше переданного ID. Поиск q доступен в обоих режимах. Сочетание after и положительного skip возвращает 400.

~~~sh
curl -i "$base?limit=2&after="
# cursor — значение X-Next-Cursor предыдущей страницы
curl -i "$base?limit=2&after=$cursor"
~~~

**Агрегация.** GET /api/v1/notes/stats выполняет pipeline с $group, $sum, $avg и $strLenCP. Ответ содержит число заметок count и среднюю длину content в кодовых точках Unicode. Для пустой коллекции оба значения равны нулю. Например, две заметки с содержимым «Привет» и «Go🙂» дают {"count":2,"avgContentLength":4.5}.

## Проверка и остановка

Тесты и статический анализ запускаются из корня проекта при работающей учебной MongoDB.

~~~sh
go test ./...
go test -race -count=1 -v ./...
go vet ./...
~~~

Тесты используют MONGO_TEST_URI, затем MONGO_URI из окружения или из .env и, наконец, настройки локального стенда. Для каждого теста создаётся изолированная база со случайным именем pz8_test_*. После проверки тест удаляет свою базу. Тест TTL ждёт, пока MongoDB самостоятельно удалит просроченный документ. При стандартном периоде монитора это обычно занимает до следующего минутного прохода.

Остановите API сочетанием Ctrl+C. Команда `docker compose down` останавливает контейнер и сохраняет данные в именованном томе.

## Если запуск или запрос завершился ошибкой

- При connection refused или i/o timeout проверьте docker compose ps, адрес MONGO_URI и доступность порта. Детали запуска видны в docker compose logs mongo.
- При отказе в аутентификации проверьте пару доступа и authSource=admin. Существующий том хранит учётные данные, созданные при его первой инициализации.
- При duplicate_title выберите свободный заголовок. Это ограничение проверяет уникальный индекс, включая одновременные запросы.
- Для чтения по ID подставляйте поле id из ответа POST. Примеры curl и PowerShell выполняются напрямую и не требуют настройки браузерного CORS.
