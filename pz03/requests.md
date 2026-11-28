# Восемь запросов к API задач

Запустите `make run` из корня проекта. Команды ниже выполняются по порядку во втором терминале из той же папки. При новом запуске хранилище пустое и первая созданная задача получит ID 1. В Windows PowerShell используйте `curl.exe`. JSON-файлы в `testdata/` сохранены в UTF-8.

1. **Проверить состояние сервера.** Ожидаются HTTP 200 и `{"status":"ok"}`.

```sh
curl -i http://127.0.0.1:8080/health
```

2. **Создать задачу «Купить молоко».** Сервер вернёт HTTP 201, `Location: /tasks/1` и объект с `done=false`.

```sh
curl -i -X POST -H "Content-Type: application/json" --data-binary "@testdata/milk.json" http://127.0.0.1:8080/tasks
```

3. **Создать задачу «Сдать отчёт».** У второй задачи будет ID 2, код ответа — 201.

```sh
curl -i -X POST -H "Content-Type: application/json" --data-binary "@testdata/report.json" http://127.0.0.1:8080/tasks
```

4. **Получить весь список.** Ожидаются HTTP 200 и два объекта в порядке создания.

```sh
curl -i http://127.0.0.1:8080/tasks
```

5. **Отфильтровать список.** Поиск подстроки «МОЛОКО» без учёта регистра вернёт только задачу № 1. curl кодирует кириллицу в query-параметре.

```sh
curl -i -G --data-urlencode "q=МОЛОКО" http://127.0.0.1:8080/tasks
```

6. **Прочитать одну задачу.** Ожидаются HTTP 200 и объект с ID 1.

```sh
curl -i http://127.0.0.1:8080/tasks/1
```

7. **Отметить задачу выполненной.** Ожидаются HTTP 200 и тот же объект с `done=true`.

```sh
curl -i -X PATCH -H "Content-Type: application/json" --data-binary "@testdata/done.json" http://127.0.0.1:8080/tasks/1
```

8. **Удалить задачу.** Ожидается HTTP 204 с пустым телом. В списке останется задача № 2.

```sh
curl -i -X DELETE http://127.0.0.1:8080/tasks/1
```
