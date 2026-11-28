# Проверка списка задач через curl

Запустите сервис с новым файлом данных, например `TODO_FILE=data/demo-01.json go run .`. В другом терминале из той же папки выполните команды по порядку. Первая задача получит ID 1, вторая — ID 2. Для нового опыта можно задать другое имя файла. В PowerShell используйте `curl.exe`. JSON-файлы в `testdata/` содержат UTF-8.

1. Проверка доступности. Ожидается 200 с текстом `OK`.

```sh
curl -i http://127.0.0.1:8080/health
```

2. Создание. Ожидается 201, ID 1, `done=false`, одинаковые время создания и время изменения. Заголовок `Location` указывает на `/api/tasks/1`.

```sh
curl -i -X POST -H "Content-Type: application/json" --data-binary "@testdata/learn.json" http://127.0.0.1:8080/api/tasks
```

3. Список. Ожидается 200 с массивом из одной задачи.

```sh
curl -i http://127.0.0.1:8080/api/tasks
```

4. Чтение по ID. Ожидается 200 и задача «Выучить chi».

```sh
curl -i http://127.0.0.1:8080/api/tasks/1
```

5. Обновление. Ожидается 200, новое название «Выучить chi глубже» и `done=true`. ID и `created_at` сохраняются.

```sh
curl -i -X PUT -H "Content-Type: application/json" --data-binary "@testdata/learn-done.json" http://127.0.0.1:8080/api/tasks/1
```

6. Создание через v1. Ожидается 201, ID 2 и `Location: /api/v1/tasks/2`.

```sh
curl -i -X POST -H "Content-Type: application/json" --data-binary "@testdata/report.json" http://127.0.0.1:8080/api/v1/tasks
```

7. Чтение первой задачи через v1. Ожидается тот же обновлённый объект.

```sh
curl -i http://127.0.0.1:8080/api/v1/tasks/1
```

8. Фильтр и пагинация. Ожидается только выполненная задача № 1, `X-Total-Count: 1`.

```sh
curl -i "http://127.0.0.1:8080/tasks?done=true&page=1&limit=1"
```

9. Следующая страница общего списка. Ожидается задача № 2, `X-Total-Count: 2`. Для проверки сохранения можно остановить и снова запустить сервер с тем же файлом перед следующей командой.

```sh
curl -i "http://127.0.0.1:8080/api/tasks?page=2&limit=1"
```

10. Удаление первой задачи. Ожидается HTTP 204 с пустым телом.

```sh
curl -i -X DELETE http://127.0.0.1:8080/api/tasks/1
```

11. Чтение после удаления. Ожидается 404 с `{"error":"task not found"}`.

```sh
curl -i http://127.0.0.1:8080/api/tasks/1
```
