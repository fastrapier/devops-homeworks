# ДЗ 2: OpenTelemetry / observability (20 баллов, дедлайн 21.10)

## Задание
1. Взять любой проект: open-source на любимом языке, прошлая семестровка, можно написать или навайбкодить.
   Примеры:
   - https://github.com/liviaerxin/fastapi-celery-postgresql
   - https://github.com/brent-stone/fastapi_demo
   - https://github.com/caarmen/fastapi-postgres-docker-example
2. Реализовать полный observability-стек:
   - **Metrics** → Prometheus → Grafana (достаточно 3–4 метрик)
   - **Logs** → Grafana Loki или Elasticsearch + Kibana (https://habr.com/ru/articles/800781/)
   - **Traces** → Jaeger
3. Упаковать всё в docker compose, k8s или dokku, на выбор
4. Показать на паре и коротко рассказать, что сделано (или PDF-отчёт)

UI-технологии можно менять, главное, чтобы были метрики, логи и трейсы.

## Разминка с пары 23.09 (входит в ДЗ)
Взять проект, добавить в него Prometheus, отрисовать в Grafana любые метрики.
Примеры: jaeger hotrod, dockersamples/example-voting-app, aws-samples/python-fastapi-demo-docker.
