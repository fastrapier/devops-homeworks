# ДЗ 4: проверки безопасности в CI/CD

Workflow: [`.github/workflows/security.yml`](../.github/workflows/security.yml) в корне репозитория.
Запускается на каждый `push`, `pull_request` и вручную (`workflow_dispatch`).

## Что проверяется

| Джоб | Инструмент | Что ищет | Когда падает |
|---|---|---|---|
| `test` | `go vet`, `go test -race` | ошибки в коде и сломанные тесты `app/` | vet нашёл проблему или тест упал |
| `secrets` | [gitleaks](https://github.com/gitleaks/gitleaks) 8.30.1 | токены, ключи, пароли во **всей истории git** (`fetch-depth: 0`) | найден хотя бы один секрет |
| `trivy` | [trivy](https://github.com/aquasecurity/trivy) v0.76.2 через `aquasecurity/trivy-action` | 1) `trivy fs` по репозиторию: уязвимые зависимости (`go.sum`), секреты в файлах, мисконфигурации (Dockerfile, а позже helm и terraform); 2) `trivy image` по собранному образу `app`: уязвимости ОС-пакетов и Go-бинаря | есть находки уровня `HIGH` или `CRITICAL`, для которых уже вышло исправление (`ignore-unfixed: true`) |

Почему так:
- gitleaks ставится из официального релиза со сверкой sha256, а не через `gitleaks-action`:
  action требует лицензию для репозиториев организаций, а голый бинарь работает везде одинаково
  и так же запускается локально.
- Все сторонние actions закреплены по SHA коммита, тег указан рядом в комментарии. Тег можно
  перевесить на вредоносный коммит (атака на цепочку поставок), а SHA подменить нельзя.
- У workflow `permissions: contents: read`, у checkout `persist-credentials: false`: токен
  не может ничего записать в репозиторий.

## Как воспроизвести локально

Из корня репозитория (`brew install gitleaks trivy`):

```bash
# секреты во всей истории текущей ветки
gitleaks git --log-opts=HEAD --redact --verbose .

# репозиторий: уязвимости зависимостей, секреты, мисконфигурации
trivy fs --scanners vuln,secret,misconfig --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1 .

# образ приложения
docker build -t cats-api:ci app
trivy image --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1 cats-api:ci

# тесты
(cd app && go vet ./... && go test -race ./...)

# линтер самого workflow
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
```

## Как показать срабатывание

Нужен показательно красный прогон: отдельная ветка с фейковым секретом. В `main` её не мержим.

```bash
git switch -c demo/leaked-secret
# Генерируем случайный ключ в формате AWS access key ID. Он ненастоящий, но
# правило aws-access-token в gitleaks его ловит. Ключ нарочно не записан в этот
# README, иначе gitleaks ругался бы на сам README в main.
key="AKIA$(LC_ALL=C tr -dc 'A-Z2-7' </dev/urandom | head -c 16)"
printf 'package main\n\nconst awsAccessKeyID = "%s"\n' "$key" > app/config_demo.go
git add app/config_demo.go && git commit -m "demo: leaked secret"
git push -u origin demo/leaked-secret
```

В Actions джоб `secrets` станет красным, в логе будет находка `aws-access-token` с файлом
и коммитом. Удалить файл следующим коммитом недостаточно: gitleaks смотрит всю историю, поэтому
ветку нужно удалить целиком (а настоящий ключ пришлось бы отозвать).

Точно так же можно уронить `trivy`: удалить из `app/Dockerfile` строку `USER 65532:65532`.
`trivy fs` найдёт мисконфигурацию `DS-0002` (Specify at least 1 USER command in Dockerfile with non-root user) уровня HIGH.

Для сдачи: ссылка на репозиторий, ссылка на зелёный прогон в `main` и ссылка на красный
прогон в `demo/leaked-secret`.
