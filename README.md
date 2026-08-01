# URL Shortener

Сервис сокращения URL на Go: принимает длинные ссылки, выдаёт короткие и редиректит по ним. Поддерживает хранение в PostgreSQL, файле или памяти, аутентификацию пользователей, сжатие ответов и асинхронное удаление ссылок.

## Возможности

- Сокращение URL через text/plain и JSON API
- Пакетное сокращение (batch)
- Редирект по короткой ссылке
- Хранение в PostgreSQL, файле или в памяти (с фолбэком)
- Аутентификация пользователя по симметрично подписанной куке (HMAC)
- Просмотр и удаление собственных ссылок
- Дедупликация: повторное сокращение того же URL возвращает существующий короткий
- Прозрачное gzip-сжатие запросов и ответов
- Структурированное логирование запросов (zap)

## Требования

- Go 1.22+
- PostgreSQL 10+ (опционально — сервис работает и без БД)

## Запуск

```bash
# в памяти (без БД и файла)
go run ./cmd/shortener

# с файловым хранилищем
go run ./cmd/shortener -f /tmp/short-url-db.json

# с PostgreSQL
go run ./cmd/shortener -d "postgres://postgres:pass@localhost:5432/postgres?sslmode=disable"
```

Сервис поднимется на `http://localhost:8080`.

## Конфигурация

Параметры задаются флагами или переменными окружения. Приоритет: **переменная окружения > флаг > значение по умолчанию**.

| Флаг | Переменная         | По умолчанию              | Описание                              |
|------|--------------------|---------------------------|---------------------------------------|
| `-a` | `SERVER_ADDRESS`   | `localhost:8080`          | Адрес запуска HTTP-сервера            |
| `-b` | `BASE_URL`         | `http://localhost:8080`   | Базовый адрес коротких ссылок         |
| `-f` | `FILE_STORAGE_PATH`| `/tmp/short-url-db.json`  | Путь к файлу хранилища (пусто — выкл.) |
| `-d` | `DATABASE_DSN`     | *(пусто)*                 | Строка подключения к PostgreSQL       |

Выбор хранилища: если задан `DATABASE_DSN` — PostgreSQL; иначе файл (если задан `FILE_STORAGE_PATH`); иначе — память.

## Эндпоинты

| Метод  | Путь                     | Описание                                            |
|--------|--------------------------|----------------------------------------------------|
| POST   | `/`                      | Сократить URL (тело — text/plain). Ответ: `201`, короткий URL. Дубль — `409` |
| POST   | `/api/shorten`           | Сократить URL (JSON `{"url":...}`). Ответ: `{"result":...}` |
| POST   | `/api/shorten/batch`     | Пакетное сокращение массива URL                    |
| GET    | `/{id}`                  | Редирект на оригинал (`307`). Удалённый — `410`    |
| GET    | `/api/user/urls`         | Ссылки пользователя. Нет куки — `401`, нет ссылок — `204` |
| DELETE | `/api/user/urls`         | Асинхронное удаление списка ссылок. Ответ — `202`  |
| GET    | `/ping`                  | Проверка соединения с БД (`200`/`500`)             |

### Примеры

```bash
# сократить
curl -X POST -d "https://practicum.yandex.ru" http://localhost:8080/

# JSON
curl -X POST -H "Content-Type: application/json" \
  -d '{"url":"https://practicum.yandex.ru"}' \
  http://localhost:8080/api/shorten

# batch
curl -X POST -H "Content-Type: application/json" \
  -d '[{"correlation_id":"1","original_url":"https://ya.ru"}]' \
  http://localhost:8080/api/shorten/batch

# мои ссылки (с сохранением куки)
curl -c cookies.txt -X POST -d "https://ya.ru" http://localhost:8080/
curl -b cookies.txt http://localhost:8080/api/user/urls
```

## Структура проекта

```
url-shortener/
├── cmd/
│   └── shortener/
│       ├── main.go          # точка входа: конфиг, сборка зависимостей, роутер, хендлеры
│       └── main_test.go     # тесты хендлеров
└── internal/
    ├── auth/                # подписанная кука + middleware аутентификации
    ├── compress/            # gzip middleware
    ├── config/              # разбор флагов и переменных окружения
    ├── logger/              # логирующий middleware на zap
    └── storage/             # хранилища: память/файл (storage.go) и PostgreSQL (db.go)
```

Хендлеры зависят от интерфейса `URLStore`, а конкретная реализация (память, файл или БД) подставляется в `main` в зависимости от конфигурации.

## Тесты

```bash
go test ./...            # прогнать все тесты
go test -v ./...         # с детализацией
go test -cover ./...     # с покрытием
```

## Технологии

- [chi](https://github.com/go-chi/chi) — HTTP-роутер
- [pgx](https://github.com/jackc/pgx) — драйвер PostgreSQL
- [zap](https://github.com/uber-go/zap) — структурированное логирование
- `database/sql`, `net/http`, `encoding/json`, `compress/gzip`, `crypto/hmac` — стандартная библиотека