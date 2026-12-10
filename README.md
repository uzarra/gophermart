# Gophermart

HTTP-сервис накопительной системы лояльности «Гофермарт» (проектная работа Яндекс Практикума).

Сервис регистрирует пользователей, принимает номера заказов, опрашивает внешнюю систему расчёта
начислений и ведёт баланс баллов лояльности с возможностью списания в счёт новых заказов.

## Стек

- Go 1.27
- HTTP: [gin](https://github.com/gin-gonic/gin)
- Хранилище: PostgreSQL ([pgx](https://github.com/jackc/pgx) через `database/sql`), миграции — [golang-migrate](https://github.com/golang-migrate/migrate)
- Аутентификация: bcrypt + JWT (HS256, [golang-jwt](https://github.com/golang-jwt/jwt))
- Денежные суммы: [shopspring/decimal](https://github.com/shopspring/decimal)
- Интеграционные тесты: [testcontainers-go](https://github.com/testcontainers/testcontainers-go)

## Структура проекта

```
cmd/gophermart/        точка входа: конфиг, сборка зависимостей, HTTP-сервер, воркер, graceful shutdown
internal/config/       загрузка конфигурации из флагов и переменных окружения
internal/handler/      HTTP API (gin): маршруты, middleware авторизации, DTO
internal/service/      бизнес-логика: регистрация/вход, заказы, баланс, проверка номера по Луну
internal/repository/   PostgreSQL: пользователи, заказы, баланс, списания
internal/accrual/      клиент системы расчёта начислений и воркер опроса
internal/model/        доменные типы и ошибки бизнес-логики
migrations/            SQL-миграции, встроенные в бинарник (применяются при старте)
```

Зависимости направлены внутрь: `handler → service → repository`, `accrual → repository`.
Интерфейсы объявлены на стороне потребителя, поэтому каждый слой тестируется с фейками.

## Конфигурация

Переменная окружения имеет приоритет над флагом.

| Флаг | Переменная окружения     | По умолчанию            | Описание                                                    |
|------|--------------------------|-------------------------|-------------------------------------------------------------|
| `-a` | `RUN_ADDRESS`            | `:8080`                 | адрес и порт HTTP-сервера                                   |
| `-d` | `DATABASE_URI`           | —                       | строка подключения к PostgreSQL (**обязательно**)           |
| `-r` | `ACCRUAL_SYSTEM_ADDRESS` | `http://localhost:9090` | адрес системы расчёта начислений                            |
| `-j` | `JWT_SECRET`             | случайный при старте    | ключ подписи токенов, не короче 32 байт                     |
|      | `TOKEN_TTL`              | `24h`                   | время жизни токена                                          |
|      | `ACCRUAL_POLL_INTERVAL`  | `1s`                    | пауза между проходами опроса системы расчёта                |
|      | `ACCRUAL_BATCH_SIZE`     | `50`                    | сколько заказов обрабатывается за один проход               |

`DATABASE_URI` — стандартный URI PostgreSQL (схема `postgres://`, пользователь, пароль, хост,
порт, имя базы и, для локальной БД без TLS, параметр `sslmode=disable`).

Если `JWT_SECRET` не задан, ключ генерируется при старте — после перезапуска все выданные токены
станут недействительными. Секреты (`JWT_SECRET`, пароль в `DATABASE_URI`) лучше передавать через
переменные окружения, а не флаги: значения флагов видны в списке процессов.

## Запуск

### Docker Compose

Поднимает PostgreSQL и сервис:

```sh
docker compose up --build
```

Сервис будет доступен на `http://localhost:8080`. Параметры подключения к БД заданы в
`docker-compose.yml`. Система расчёта ожидается на хосте по адресу `http://localhost:9090`
(из контейнера — `host.docker.internal:9090`).

### Локально

1. Поднять PostgreSQL. Пароль берётся из переменной окружения `POSTGRES_PASSWORD` текущего shell:

   ```sh
   export POSTGRES_PASSWORD=...   # придумайте пароль
   docker run -d --name gophermart-db \
     -e POSTGRES_USER=gophermart -e POSTGRES_PASSWORD -e POSTGRES_DB=gophermart \
     -p 5432:5432 postgres:16-alpine
   ```

2. Задать `DATABASE_URI` (пользователь `gophermart`, пароль из шага 1, хост `localhost:5432`,
   база `gophermart`, `sslmode=disable`) и запустить сервис:

   ```sh
   export DATABASE_URI=...
   go run ./cmd/gophermart -r http://localhost:9090
   ```

   Строку подключения можно передать и флагом: `go run ./cmd/gophermart -d "$DATABASE_URI"`.
   Переменная окружения предпочтительнее: значение флага видно в списке процессов и
   остаётся в истории shell, а в строке подключения содержится пароль.

Миграции применяются автоматически при старте. Если система расчёта недоступна, сервис работает,
а воркер пишет в лог ошибки подключения; заказы остаются в статусе `NEW`.

### Сборка бинарника

```sh
go build -o gophermart ./cmd/gophermart
./gophermart -a :8080 -r http://localhost:9090                     # DATABASE_URI из окружения
./gophermart -a :8080 -r http://localhost:9090 -d "$DATABASE_URI"  # или явно флагом
```

## API

Регистрация и вход возвращают токен в заголовке ответа `Authorization: Bearer <token>`.
Все остальные запросы должны передавать этот заголовок.

| Метод  | Путь                         | Описание                         | Коды ответа                         |
|--------|------------------------------|----------------------------------|-------------------------------------|
| `POST` | `/api/user/register`         | регистрация                      | 200, 400, 409, 500                  |
| `POST` | `/api/user/login`            | аутентификация                   | 200, 400, 401, 500                  |
| `POST` | `/api/user/orders`           | загрузка номера заказа           | 200, 202, 400, 401, 409, 422, 500   |
| `GET`  | `/api/user/orders`           | список заказов (новые сверху)    | 200, 204, 401, 500                  |
| `GET`  | `/api/user/balance`          | текущий баланс                   | 200, 401, 500                       |
| `POST` | `/api/user/balance/withdraw` | списание баллов                  | 200, 400, 401, 402, 422, 500        |
| `GET`  | `/api/user/withdrawals`      | история списаний (новые сверху)  | 200, 204, 401, 500                  |

Особенности формата:

- суммы в JSON передаются числами (`{"current": 500.5, "withdrawn": 42}`);
- даты — в RFC3339, в UTC (`2026-12-03T11:12:36Z`);
- номер заказа проверяется алгоритмом Луна (422, если не проходит);
- сумма списания должна быть положительной и иметь не более двух знаков после запятой (иначе 400);
- повторное списание в счёт того же номера заказа возвращает 422.

### Пример

```sh
BASE=http://localhost:8080/api/user

# регистрация и сохранение токена
TOKEN=$(curl -s -D - -o /dev/null -X POST $BASE/register \
  -H 'Content-Type: application/json' -d '{"login":"alice","password":"secret"}' \
  | grep -i '^authorization:' | awk '{print $3}' | tr -d '\r')

# загрузка заказа (202)
curl -i -X POST $BASE/orders -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: text/plain' -d '12345678903'

# список заказов и баланс
curl -s $BASE/orders  -H "Authorization: Bearer $TOKEN"
curl -s $BASE/balance -H "Authorization: Bearer $TOKEN"

# списание
curl -i -X POST $BASE/balance/withdraw -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"order":"2377225624","sum":100}'
```

Номера, проходящие проверку Луна, для ручных тестов: `12345678903`, `79927398713`,
`4561261212345467`, `2377225624`, `9278923470`.

## Как это работает

### Обработка заказов

1. Пользователь загружает номер — заказ сохраняется в статусе `NEW`.
2. Воркер (`internal/accrual`) раз в `ACCRUAL_POLL_INTERVAL` берёт до `ACCRUAL_BATCH_SIZE` заказов
   в статусах `NEW`/`PROCESSING` (самые старые первыми) и запрашивает `GET /api/orders/{number}`
   у системы расчёта.
3. Статусы системы расчёта переводятся так:

   | Система расчёта            | Gophermart                                 |
   |----------------------------|--------------------------------------------|
   | `REGISTERED`, `PROCESSING` | `PROCESSING`                               |
   | `INVALID`                  | `INVALID`                                  |
   | `PROCESSED`                | `PROCESSED`                                |
   | ответ 204                  | без изменений, повтор в следующем проходе  |

4. При `PROCESSED` начисление зачисляется на баланс в той же транзакции, что и смена статуса.
5. При ответе 429 воркер прерывает текущий проход и ждёт время из `Retry-After`
   (60 секунд, если заголовка нет).

### Гарантии

- **Нет двойного начисления.** Статус заказа меняется только из `NEW`/`PROCESSING`; повторный
  `PROCESSED` для уже обработанного заказа ничего не делает.
- **Нет ухода в минус.** Проверка остатка и списание выполняются одним условным `UPDATE`
  (`... WHERE balance >= sum`), поэтому параллельные списания не превышают баланс.
- **Атомарность списания.** Списание с баланса и запись в историю — одна транзакция:
  при повторном номере заказа баланс не меняется.
- **Graceful shutdown.** По `SIGINT`/`SIGTERM` сервер перестаёт принимать запросы, воркер
  завершает работу, и только потом закрывается соединение с БД.

## Тесты

```sh
# все тесты
go test ./...

# без кэша результатов
go test ./... -count=1

# с детектором гонок
go test ./... -race

# покрытие
go test ./... -coverprofile=cover.out
go tool cover -func=cover.out | tail -1    # общий процент
go tool cover -html=cover.out              # отчёт по строкам в браузере
```

### Интеграционные тесты репозитория

Тесты `internal/repository` поднимают PostgreSQL в контейнере через testcontainers,
поэтому нужен запущенный Docker (Docker Desktop, Rancher Desktop, Colima и т. п.).

- Если Docker недоступен, тесты репозитория **пропускаются** (видно с флагом `-v`:
  `--- SKIP ... postgres is not available`), а покрытие пакета будет 0%.
- Флаг `-short` пропускает их принудительно: `go test ./... -short`.
- Первый запуск скачивает образ `postgres:16-alpine`, это может занять время.
- Для Colima/Podman может понадобиться задать `DOCKER_HOST`
  и `TESTCONTAINERS_RYUK_DISABLED=true`.

Остальные пакеты (`handler`, `service`, `accrual`, `config`) тестируются без внешних
зависимостей — на фейках и `httptest`.

## Миграции

Файлы лежат в `migrations/`, встраиваются в бинарник и применяются при старте сервиса.
Создать новую миграцию:

```sh
migrate create -ext sql -dir migrations -seq <name>
```