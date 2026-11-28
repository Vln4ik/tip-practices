# Технологии индустриального программирования

16 самостоятельных практических работ на Go. У каждой работы свой модуль и README. Откройте папку нужной практики и выполняйте команды из неё. В отдельном сдаваемом архиве той же работы исходники расположены рядом с отчётом.

| ПЗ | Тема | Проект и инструкция | Исходная публикация | Архив для сдачи |
| ---: | --- | --- | --- | --- |
| 1 | Первый HTTP-сервис на Go | [pz01/](pz01/) · [README](pz01/README.md) | [Репозиторий](https://github.com/Vln4ik/tip-helloapi-pz1) | ПЗ-01 — Первый HTTP-сервис на Go.zip |
| 2 | Структура Go-проекта | [pz02/](pz02/) · [README](pz02/README.md) | В этом репозитории | ПЗ-02 — Структура Go-проекта.zip |
| 3 | HTTP-сервер задач | [pz03/](pz03/) · [README](pz03/README.md) | В этом репозитории | ПЗ-03 — HTTP-сервер задач.zip |
| 4 | Список задач на chi | [pz04/](pz04/) · [README](pz04/README.md) · [PDF](pz04/%D0%9E%D1%82%D1%87%D1%91%D1%82%20%D0%9F%D0%97%20%E2%84%96%204%20%E2%80%94%20%D0%A5%D0%B0%D1%80%D0%B0%D0%B1%D1%80%D0%B8%D0%BD.pdf) | В этом репозитории | ПЗ-04 — Список задач на chi.zip |
| 5 | PostgreSQL из Go | [pz05/](pz05/) · [README](pz05/README.md) · [PDF](pz05/%D0%9E%D1%82%D1%87%D1%91%D1%82%20%D0%9F%D0%97%20%E2%84%96%205%20%E2%80%94%20%D0%A5%D0%B0%D1%80%D0%B0%D0%B1%D1%80%D0%B8%D0%BD.pdf) | В этом репозитории | ПЗ-05 — PostgreSQL из Go.zip |
| 6 | Заметки на GORM | [pz06/](pz06/) · [README](pz06/README.md) | [Репозиторий](https://github.com/Vln4ik/tip-gorm-pz6) | ПЗ-06 — Заметки на GORM.zip |
| 7 | Кэш на Redis | [pz07/](pz07/) · [README](pz07/README.md) | [Репозиторий](https://github.com/Vln4ik/tip-redis-pz7) | ПЗ-07 — Кэш на Redis.zip |
| 8 | Заметки в MongoDB | [pz08/](pz08/) · [README](pz08/README.md) | [Репозиторий](https://github.com/Vln4ik/pz8-mongo) | ПЗ-08 — Заметки в MongoDB.zip |
| 9 | Регистрация и вход | [pz09/](pz09/) · [README](pz09/README.md) | [Папка практики](https://github.com/Vln4ik/tip-practices-09-16/tree/4abcecb136cba0f70d87139d9958a8b321377c9a/pz09) | ПЗ-09 — Регистрация и вход.zip |
| 10 | JWT и управление доступом | [pz10/](pz10/) · [README](pz10/README.md) | [Папка практики](https://github.com/Vln4ik/tip-practices-09-16/tree/4abcecb136cba0f70d87139d9958a8b321377c9a/pz10) | ПЗ-10 — JWT и управление доступом.zip |
| 11 | Проектирование REST API | [pz11/](pz11/) · [README](pz11/README.md) | [Папка практики](https://github.com/Vln4ik/tip-practices-09-16/tree/4abcecb136cba0f70d87139d9958a8b321377c9a/pz11) | ПЗ-11 — Проектирование REST API.zip |
| 12 | Swagger и OpenAPI | [pz12/](pz12/) · [README](pz12/README.md) | [Папка практики](https://github.com/Vln4ik/tip-practices-09-16/tree/4abcecb136cba0f70d87139d9958a8b321377c9a/pz12) | ПЗ-12 — Swagger и OpenAPI.zip |
| 13 | Профилирование Go | [pz13/](pz13/) · [README](pz13/README.md) | [Папка практики](https://github.com/Vln4ik/tip-practices-09-16/tree/4abcecb136cba0f70d87139d9958a8b321377c9a/pz13) | ПЗ-13 — Профилирование Go.zip |
| 14 | Оптимизация PostgreSQL | [pz14/](pz14/) · [README](pz14/README.md) | [Папка практики](https://github.com/Vln4ik/tip-practices-09-16/tree/4abcecb136cba0f70d87139d9958a8b321377c9a/pz14) | ПЗ-14 — Оптимизация PostgreSQL.zip |
| 15 | Модульные тесты | [pz15/](pz15/) · [README](pz15/README.md) | [Папка практики](https://github.com/Vln4ik/tip-practices-09-16/tree/4abcecb136cba0f70d87139d9958a8b321377c9a/pz15) | ПЗ-15 — Модульные тесты.zip |
| 16 | Интеграционные тесты | [pz16/](pz16/) · [README](pz16/README.md) | [Папка практики](https://github.com/Vln4ik/tip-practices-09-16/tree/4abcecb136cba0f70d87139d9958a8b321377c9a/pz16) | ПЗ-16 — Интеграционные тесты.zip |

## Запуск отдельной работы

Например, для проекта из ПЗ № 2 выполните следующие команды.

~~~sh
git clone https://github.com/Vln4ik/tip-practices.git
cd tip-practices/pz02
go test ./...
go run ./cmd/myapp
~~~

Для ПЗ № 1 есть проверка на Windows, для ПЗ № 16 — интеграционные тесты с PostgreSQL в Docker. Инфраструктура и параметры для каждой практики указаны в её README.

Отчёты ПЗ № 4 и № 5 входят также в соответствующие папки GitHub. Остальные отчёты находятся в комплекте для сдачи.
