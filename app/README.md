# cats-api

Маленький HTTP-сервис на Go: CRUD котиков в PostgreSQL. Его переиспользуют все домашки в этом
репозитории: в ДЗ 4 CI проверяет его безопасность, в ДЗ 2 с него собирают метрики, логи и трейсы,
в ДЗ 3 его разворачивают в k3s через helm.

Что уже есть для observability:
- **метрики** Prometheus на `/metrics`;
- **логи** в stdout, одна JSON-строка на событие (`log/slog`), в логе запроса есть `trace_id`;
- **трейсы** OpenTelemetry: спан на каждый HTTP-запрос (`otelhttp`), дочерние спаны на
  SQL-запросы и на вызовы соседних сервисов (с передачей `traceparent`). Экспорт идёт по OTLP/HTTP, только если задан `OTEL_EXPORTER_OTLP_ENDPOINT`.
  Если он не задан, трейсинг ничего не делает, и внешние сервисы для запуска не нужны.

## Запуск локально

Нужен только Docker.

```bash
docker network create cats-net

docker run -d --name cats-db --network cats-net \
  -e POSTGRES_USER=cats -e POSTGRES_PASSWORD=cats -e POSTGRES_DB=cats \
  postgres:18-alpine

docker build -t cats-api app/      # из корня репозитория
docker run -d --name cats-api --network cats-net -p 8080:8080 \
  -e DATABASE_URL='postgres://cats:cats@cats-db:5432/cats?sslmode=disable' \
  cats-api

curl localhost:8080/readyz
curl -X POST localhost:8080/cats -d '{"name":"Murzik","age":3}'
curl localhost:8080/cats
curl -s localhost:8080/metrics | grep cats_created_total
docker logs cats-api

# убрать за собой
docker rm -f cats-api cats-db && docker network rm cats-net
```

Без Docker: `cd app && DATABASE_URL=postgres://... go run .`

Таблица `cats` создаётся при старте (`CREATE TABLE IF NOT EXISTS`). Если база ещё не поднялась,
сервис повторяет попытку раз в секунду, но не дольше 30 секунд.

Тесты (база не нужна, вместо неё in-memory фейк): `cd app && go test ./...`

## Эндпоинты

| Метод и путь | Что делает |
|---|---|
| `GET /healthz` | liveness: процесс жив, базу не проверяет |
| `GET /readyz` | readiness: `200`, если база отвечает на ping, иначе `503` |
| `GET /cats` | список котиков |
| `POST /cats` | создать котика, тело `{"name":"Murzik","age":3}`, ответ `201` |
| `GET /cats/{id}` | один котик или `404` |
| `DELETE /cats/{id}` | удалить котика: `204`, или `404`, если такого нет |
| `GET /cats/{id}/profile` | котик + факт из cat-facts + осмотр из vet-clinic (ДЗ 2). Соседние сервисы опрашиваются параллельно; если какой-то не ответил или не задан его адрес, ответ всё равно `200`, но без его данных и с `"degraded":["vet-clinic"]` |
| `GET /metrics` | метрики Prometheus |

## Метрики

| Метрика | Тип | Метки |
|---|---|---|
| `http_requests_total` | counter | `method`, `route` (шаблон вида `/cats/{id}`), `status` |
| `http_request_duration_seconds` | histogram | те же |
| `cats_created_total` | counter | бизнес-метрика: сколько котиков создано |
| `go_*`, `process_*` | стандартные | рантайм Go и процесс |

## Переменные окружения

| Переменная | По умолчанию | Описание |
|---|---|---|
| `DATABASE_URL` | обязательна | строка подключения pgx, например `postgres://user:pass@host:5432/db?sslmode=disable` |
| `PORT` | `8080` | порт HTTP-сервера |
| `FACTS_URL` | не задан | адрес cat-facts для `/profile`, например `http://cat-facts:8080` |
| `VET_URL` | не задан | адрес vet-clinic для `/profile`, например `http://vet-clinic:8080` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | не задан, трейсинг выключен | OTLP/HTTP-коллектор, например `http://jaeger:4318` |
| `OTEL_SERVICE_NAME` | `cats-api` | имя сервиса в трейсах |
| остальные `OTEL_*` | | стандартные переменные OpenTelemetry SDK (sampler, headers, timeout…) |

## Образ

Сборка multi-stage: Go кросс-компилирует статический бинарь, итоговый образ
`gcr.io/distroless/static-debian13:nonroot` (~35 МБ, без shell, uid 65532).
Мультиархитектурная сборка:

```bash
docker buildx build --platform linux/amd64,linux/arm64 -t cats-api app/
```

При `docker stop` (SIGTERM) сервис перестаёт принимать новые запросы и дожидается текущих,
но не дольше 10 секунд.
