# ДЗ 2: observability для cats-api

Условие: [TASK.md](TASK.md). Приложение: [`app/`](../app) (Go, CRUD котиков в PostgreSQL).
Для наглядных распределённых трейсов рядом работают два маленьких сервиса из [`services/`](services/):
`cat-facts` (факты о котиках) и `vet-clinic` (осмотр котика).
Весь стек поднимается одним `docker compose`: метрики в Prometheus, логи в Loki, трейсы в Jaeger,
всё вместе смотрим в Grafana.

```mermaid
flowchart LR
  loadgen[loadgen<br/>curl-цикл] -->|HTTP| app[cats-api]
  app -->|SQL| pg[(PostgreSQL)]
  app -->|GET /fact| facts[cat-facts]
  app -->|GET /checkup| vet[vet-clinic]
  vet -->|GET /fact?topic=health| facts
  prom[Prometheus] -->|scrape /metrics| app
  app -->|stdout JSON| docker[(Docker API)]
  alloy[Grafana Alloy] -->|docker.sock| docker
  alloy -->|push| loki[Loki]
  app & facts & vet -->|OTLP/HTTP :4318| jaeger[Jaeger v2]
  grafana[Grafana] --> prom
  grafana --> loki
  grafana --> jaeger
```

| Сигнал | Откуда (подробно в [app/README.md](../app/README.md)) | Куда |
|---|---|---|
| Метрики | `/metrics` | Prometheus |
| Логи | JSON в stdout, в записи запроса есть `trace_id` | Alloy → Loki: лейблы `service`, `container`, `level`; `trace_id`/`span_id` в structured metadata |
| Трейсы | OTLP/HTTP: спан на запрос + дочерние `db.query`; вызовы cat-facts и vet-clinic | Jaeger |

## Распределённый трейс: `GET /cats/{id}/profile`

Ручка собирает карточку котика из трёх сервисов: котик из базы, факт из `cat-facts` и осмотр из
`vet-clinic`, которая сама ходит в `cat-facts` за советом по уходу. Контекст трейса передаётся в
заголовке `traceparent` (otelhttp на клиенте и сервере), поэтому в Jaeger получается один трейс:

```text
cats-api    GET /cats/{id}/profile                    ████████████████████  52 ms
cats-api      db.query                                ▏
cats-api      GET vet-clinic:8080/checkup             ████████████████████
vet-clinic      GET /checkup                          ████████████████████
vet-clinic        vet.examine                         ████████████████
vet-clinic        GET cat-facts:8080/fact                             ████
cat-facts           GET /fact                                         ████
cat-facts             facts.lookup                                    ████
cats-api      GET cat-facts:8080/fact                 ████
cat-facts       GET /fact                             ████
cat-facts         facts.lookup                        ████
```

На этом трейсе видно:
- **параллельные вызовы**: cats-api опрашивает cat-facts и vet-clinic одновременно, общее время
  определяет более медленный;
- **последовательную цепочку**: vet-clinic сначала «осматривает» котика (`vet.examine`), потом идёт
  в cat-facts;
- **выбросы задержки**: в 5% запросов у cat-facts «промах кэша», `facts.lookup` идёт в 10 раз дольше
  (атрибут `facts.cache_hit=false`);
- **ошибки**: vet-clinic в 10% запросов отвечает 503 (`FAIL_RATE`). Спаны подсвечены красным, а
  cats-api всё равно отвечает 200, только без осмотра: `"degraded":["vet-clinic"]`. В логах обоих
  сервисов один и тот же `trace_id`.

Карта сервисов: Jaeger UI → **System Architecture**, или в Grafana кнопка **Node graph** в трейсе.

Корреляция в Grafana: у записи лога в Loki есть поле **TraceID** со ссылкой на трейс в Jaeger;
из спана в Jaeger кнопка **Logs for this span** открывает логи этого запроса в Loki.

## Что в каталоге

| Файл | Что это |
|---|---|
| `docker-compose.yml` | все сервисы, версии образов закреплены |
| `prometheus/prometheus.yml` | scrape cats-api и самого Prometheus |
| `loki/loki.yaml` | Loki single binary, хранение на диске |
| `alloy/config.alloy` | сбор логов контейнеров проекта, парсинг JSON cats-api |
| `grafana/provisioning/` | источники данных (Prometheus, Loki, Jaeger) и провайдер дашбордов |
| `grafana/dashboards/cats-api.json` | дашборд: RPS, p95, доля 4xx/5xx, котики в минуту, логи |
| `services/` | cat-facts и vet-clinic: Go-модуль, общий пакет `obs` (трейсы, логи), один образ на оба |
| `loadgen/loadgen.sh` | генератор нагрузки: создаёт, читает, удаляет котиков, запрашивает профиль, шлёт запросы с 404 и 400 |

Версии всех образов закреплены в `docker-compose.yml`. Jaeger намеренно 2.20.0, а не новее:
почему, написано в комментарии там же
([grafana-jaeger-datasource#87](https://github.com/grafana/grafana-jaeger-datasource/issues/87)).

## Запуск

```bash
cd hw2-observability
cp .env.example .env        # задать пароли Postgres и админа Grafana
docker compose up -d --build
docker compose ps           # postgres, prometheus, jaeger, grafana: healthy; cat-facts, vet-clinic: running
```

Через минуту на графиках появятся данные (их создаёт loadgen).

| Что | Адрес |
|---|---|
| Grafana (без логина, дашборд открывается на главной) | http://localhost:3000 |
| Prometheus | http://localhost:9090 |
| Jaeger UI | http://localhost:16686 |
| Loki API | http://localhost:3100 |
| Alloy UI (граф компонентов) | http://localhost:12345 |
| cats-api | http://localhost:8080/cats |
| Профиль котика (трейс через 3 сервиса) | http://localhost:8080/cats/{id}/profile |

Порты слушают только `127.0.0.1`. В Grafana анонимный вход с ролью Admin, это удобно для показа
на паре; пароль настоящего админа берётся из `.env`.

## Сценарий показа (2–3 минуты)

1. **Grafana → дашборд «cats-api: метрики и логи».** RPS по маршрутам, p95 latency
   (`histogram_quantile` по гистограмме), доля 4xx (loadgen специально шлёт запросы с 404 и 400),
   скорость создания котиков (`cats_created_total`).
2. **Лог с ошибкой.** В панели «ошибки» раскрыть запись со `status: 404`. Видны лейблы `service`,
   `level` и поле `trace_id`, рядом кнопка **Open trace in Jaeger**.
3. **Переход в трейс.** По кнопке открывается трейс: корневой спан `GET /cats/{id}`
   (`http.response.status_code=404`) и дочерний `db.query` с текстом SQL. Тот же трейс можно найти
   в Jaeger UI по trace_id. Обратный переход: в спане кнопка **Logs for this span** открывает
   логи этого запроса в Loki.
4. **Распределённый трейс.** Jaeger UI → Service `cats-api`, Operation `GET /cats/{id}/profile`.
   Открыть трейс: три сервиса, параллельные вызовы, цепочка vet-clinic → cat-facts. Найти трейс с
   ошибкой (Tags: `error=true`): 503 от vet-clinic, ответ cats-api 200 с `degraded`.
   Свой запрос: `curl localhost:8080/cats` (взять id), затем `curl localhost:8080/cats/<id>/profile`.
5. **Настоящая ошибка (по желанию).** `docker compose stop postgres`: появятся ответы 500,
   логи с `level=ERROR` и рост 5xx на графике. Потом `docker compose start postgres`.

## Остановка

```bash
docker compose down        # остановить
docker compose down -v     # остановить и удалить тома (данные Postgres, Prometheus, Loki)
```

## Ограничения

- У cats-api и Loki нет healthcheck: образы distroless, внутри нечем делать запрос
  (как это обходится, написано в `docker-compose.yml`).
- Нижний бакет гистограммы в приложении 5 мс (`prometheus.DefBuckets`), а запросы обычно быстрее,
  так что p95 почти всегда около 4,75 мс. Это значение интерполяции внутри первого бакета, а не
  точная задержка.
- Jaeger хранит трейсы в памяти, после перезапуска контейнера они пропадают.
