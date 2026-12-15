# Домашние задания по DevOps (11-311, 11-312)

Все задания построены вокруг одного приложения — [`app/`](app/) (cats-api): Go-сервис с Postgres,
метриками Prometheus, JSON-логами и трейсами OpenTelemetry. Образ собирается в CI и публикуется в
`ghcr.io/fastrapier/devops-homeworks/cats-api` (amd64 + arm64).

| ДЗ | Тема | Где | Что внутри |
|----|------|-----|------------|
| 2 | Observability | [`hw2-observability/`](hw2-observability/) | docker compose: Prometheus + Grafana (дашборд), Loki + Alloy (логи), Jaeger (трейсы через 3 сервиса), корреляция лог → трейс |
| 3 | Kubernetes | [`hw3-k8s-cnpg-helm/`](hw3-k8s-cnpg-helm/) | k3s на 3 VM, CloudNativePG (1 primary + 2 реплики), бэкапы в MinIO и восстановление, helm-чарт, 3 инстанса приложения |
| 4 | Безопасность в CI/CD | [`hw4-ci-security/`](hw4-ci-security/), [`.github/workflows/security.yml`](.github/workflows/security.yml) | gitleaks (секреты), trivy (уязвимости и мисконфигурации репозитория и образа) |
| 5 | Terraform + Ansible | [`hw5-terraform-ansible/`](hw5-terraform-ansible/) | VM на libvirt через terraform, nginx со страницей через ansible |

Условия заданий — в `TASK.md` в каждой папке, инструкции запуска и демо — в `README.md` там же.

## CI

- [`security`](.github/workflows/security.yml) — на каждый push: `go vet` + тесты, gitleaks, trivy.
- [`image`](.github/workflows/image.yml) — на push в `main`: сборка и публикация образа cats-api в GHCR.

## Материалы преподавателя, на которые опирались

- dokku-демо: https://github.com/yulyaaamih/demo-app-for-dokku
- k8s/cnpg: https://github.com/yulyaaamih/cats
- terraform/ansible: https://github.com/yulyaaamih/aws-demo
