# ДЗ 3: k3s + CloudNativePG + бэкапы + helm

Приложение [cats-api](../app/README.md) (CRUD котиков на Go, образ
`ghcr.io/fastrapier/devops-homeworks/cats-api:sha-511569e`) развёрнуто в k3s на трёх VM
(lima на Mac). PostgreSQL поднят оператором CloudNativePG (1 primary + 2 реплики), бэкапы через
плагин barman-cloud идут в MinIO. Приложение и кластер БД ставит один helm-чарт.
Задание: [TASK.md](TASK.md).

## Требования и чем они закрыты

| Требование | Чем закрыто |
|---|---|
| k3s (+10) | 3 VM: `hw3-k3s-server` (control-plane) и `hw3-k3s-worker1/2` (лейбл `node-role.kubernetes.io/worker=worker`), k3s `v1.37.2+k3s1`: [scripts/01-vms.sh](scripts/01-vms.sh), [scripts/02-k3s.sh](scripts/02-k3s.sh) |
| cnpg: мастер и реплики | `Cluster cats-db` на 3 инстанса, `podAntiAffinityType: required`: по инстансу на узел ([chart/templates/postgres.yaml](chart/templates/postgres.yaml)) |
| бэкапы | плагин barman-cloud: непрерывный архив WAL + `ScheduledBackup` (ежедневно и сразу после установки) + ручной `kubectl cnpg backup`, хранилище MinIO ([chart/templates/backup.yaml](chart/templates/backup.yaml)); восстановление в новый кластер ([scripts/demo-3-restore.sh](scripts/demo-3-restore.sh)) |
| helm | свой чарт [chart/](chart/): Deployment, Service, PDB, Cluster, ObjectStore, ScheduledBackup |
| несколько инстансов приложения | `replicaCount: 3`, `topologySpreadConstraints` по `kubernetes.io/hostname`: по поду на узел |

## Структура

```
hw3-k8s-cnpg-helm/
├── lima/k3s-node.yaml          # шаблон VM (2 CPU, 3 GiB, 12 GiB, Ubuntu 24.04, сеть user-v2)
├── scripts/
│   ├── common.sh               # имена, версии, KUBECONFIG, общие функции
│   ├── 01-vms.sh               # создать/запустить 3 VM
│   ├── 02-k3s.sh               # k3s server -> workers с токеном, лейблы, kubeconfig
│   ├── 03-platform.sh          # cert-manager, cnpg, barman-cloud, MinIO + бакет
│   ├── 04-deploy.sh            # helm upgrade --install и ожидание готовности
│   ├── stop-vms.sh             # остановить VM (запуск снова — 01-vms.sh)
│   ├── wait-ready.sh           # дождаться готовности кластера после запуска VM
│   └── demo-{1..4}-*.sh        # демо: статус, бэкап, восстановление, failover
├── chart/                      # helm-чарт: cats-api, cnpg Cluster, ObjectStore + ScheduledBackup
└── manifests/minio.yaml        # MinIO (Deployment, PVC, Service) + Job создания бакета
```

## Схема

```mermaid
flowchart TD
  mac["Mac: kubectl / helm<br>KUBECONFIG=~/.kube/hw3-k3s.yaml"]
  mac -- "127.0.0.1:16443 (проброс lima)" --> api
  subgraph lan ["сеть lima user-v2, 192.168.104.0/24"]
    subgraph srv ["hw3-k3s-server"]
      api["k3s API :6443"]
      a1["cats-api"]
      p1["cats-db-N"]
    end
    subgraph workers ["workers"]
      direction LR
      subgraph w1 ["hw3-k3s-worker1"]
        a2["cats-api"]
        p2["cats-db-N"]
      end
      subgraph w2 ["hw3-k3s-worker2"]
        a3["cats-api"]
        p3["cats-db-N"]
      end
    end
  end
  minio[("MinIO, бакет backups")]
  a1 & a2 & a3 -- "svc cats-db-rw" --> p1
  p1 -. "потоковая репликация" .-> p2 & p3
  p1 -- "WAL + base backup (barman-cloud)" --> minio
```

`cats-db-rw` всегда указывает на текущий primary (на схеме — `p1`, после failover это другой
инстанс). MinIO работает на одном из узлов, в namespace `minio`.

Сеть: у каждой VM интерфейс `eth0` в сети lima **user-v2** (виртуальный коммутатор
gvisor-tap-vsock): VM видят друг друга по адресам `192.168.104.x` и ходят в интернет через NAT.
С Mac в кластер попадаем только через проброс `127.0.0.1:16443 -> server:6443` (его настраивает
lima, сертификат k3s выписан и на `127.0.0.1`). Почему не другие варианты:
- **vzNAT**: macOS изолирует VM в этой сети друг от друга (у членов `bridge100` флаг `PRIVATE`),
  worker не достучится до server;
- штатная сеть lima: у всех VM один адрес `192.168.5.15`;
- `lima: shared` требует ставить `socket_vmnet` через sudo.

Прокси хоста в VM не передаётся (`propagateProxyEnv: false` и пустые `*_proxy` в
[lima/k3s-node.yaml](lima/k3s-node.yaml)): lima подхватывает системный прокси macOS, а с ним
apt/curl внутри VM работали нестабильно.

## Версии

| Компонент | Версия | Откуда |
|---|---|---|
| k3s | v1.37.2+k3s1 | `get.k3s.io` с `INSTALL_K3S_VERSION` |
| cert-manager | v1.21.3 | `cert-manager.yaml` из релиза GitHub |
| CloudNativePG | 1.30.2 | `cnpg-1.30.2.yaml` из релиза (то же, что `kubectl cnpg install generate`) |
| plugin-barman-cloud | v0.16.0 | `manifest.yaml` из релиза (требует cnpg ≥ 1.30 и cert-manager) |
| PostgreSQL | 18.7 | `ghcr.io/cloudnative-pg/postgresql:18.7-minimal-trixie` (barman в образе не нужен: бэкапы делает сайдкар плагина) |
| MinIO | RELEASE.2026-08-04 | `pgsty/minio` (в нём же клиент `mc`): официальные образы `minio/minio` больше не публикуются |

Брали последние релизы, которым на момент работы (декабрь 2026) было не меньше двух недель.

## Запуск с нуля

Нужны: macOS на Apple Silicon, `lima` ≥ 2.0, `kubectl`, `helm`, `jq`, плагин cnpg.

```bash
brew install lima kubectl helm jq kubectl-cnpg
cd hw3-k8s-cnpg-helm

./scripts/01-vms.sh       # ~1-5 мин: 3 VM
./scripts/02-k3s.sh       # ~1 мин: k3s, 3 узла Ready, kubeconfig в ~/.kube/hw3-k3s.yaml
./scripts/03-platform.sh  # ~1-2 мин: cert-manager, cnpg, barman-cloud, MinIO
./scripts/04-deploy.sh    # ~2-3 мин: helm-релиз cats, ждёт PostgreSQL и приложение

export KUBECONFIG=~/.kube/hw3-k3s.yaml   # для ручных команд kubectl/helm
```

Скрипты идемпотентны: при повторном запуске пропускают то, что уже сделано. Креды MinIO
генерирует `03-platform.sh` (`openssl rand`) и кладёт в Secret `minio-creds` в namespace `minio`;
`04-deploy.sh` копирует его в `cats`, где его читает ObjectStore. В репозитории кредов нет.
`~/.kube/config` скрипты не трогают. Для бэкапов используется root-пользователь MinIO: для
учебного стенда это допустимо, в проде завели бы отдельного пользователя с доступом к одному бакету.

## Демо для преподавателя

```bash
./scripts/demo-1-status.sh    # узлы, поды app на разных узлах, роли pg, kubectl cnpg status, бэкапы
./scripts/demo-2-backup.sh    # котики через API -> ручной бэкап -> base/ и wals/ в MinIO
./scripts/demo-3-restore.sh   # кластер cats-db-restore из бэкапа, сверка таблицы cats
./scripts/demo-4-failover.sh  # удалить под primary -> реплика стала primary, API отвечает
```

Бэкапы снимаются с primary (`spec.backup.target: primary` в Cluster): тогда PostgreSQL в конце
бэкапа сам переключает WAL-сегмент и ждёт его архивации, и бэкап сразу годится для
восстановления. С реплики (по умолчанию в cnpg) последний сегмент попал бы в архив только после
следующего переключения WAL на primary, и восстановление сразу после бэкапа не дошло бы до него.

Пример вывода (сокращён):

```
$ kubectl -n cats get pods -o wide -L cnpg.io/instanceRole
NAME                       READY   STATUS    NODE              INSTANCEROLE
cats-api-bd8c6d4c6-mfbpj   1/1     Running   hw3-k3s-server
cats-api-bd8c6d4c6-rfd8d   1/1     Running   hw3-k3s-worker2
cats-api-bd8c6d4c6-w6mfs   1/1     Running   hw3-k3s-worker1
cats-db-1                  2/2     Running   hw3-k3s-server    primary
cats-db-2                  2/2     Running   hw3-k3s-worker2   replica
cats-db-3                  2/2     Running   hw3-k3s-worker1   replica

$ ./scripts/demo-4-failover.sh
==> Удаляем под primary: cats-db-2
1s: primary=cats-db-2, GET /cats -> 200
11s: primary=cats-db-2, GET /cats -> 500
12s: primary=cats-db-1, GET /cats -> 200
```

В Cluster задан `smartShutdownTimeout: 10`: иначе удалённый primary до 180 секунд ждёт, пока
пул соединений cats-api отключится сам, и failover начинается только после этого.

## Остановить и запустить VM

```bash
./scripts/stop-vms.sh       # остановить (не удаляя)
./scripts/01-vms.sh         # запустить снова (~20 с)
./scripts/wait-ready.sh     # ждать, пока все поды Ready и cats-api отвечает на /readyz (~30 с)
./scripts/demo-1-status.sh
```

Проверено: после stop/start кластер отвечает примерно через 50 секунд, котики на месте, роли
primary/replica и архив WAL в порядке. Адреса VM в user-v2 сохраняются между перезапусками,
поэтому k3s поднимается без перенастройки. Поды приложения стартуют после базы: init-контейнер
`wait-for-db` ждёт `pg_isready` на строке подключения из секрета `cats-db-app` (сам сервис
ретраит базу только 30 секунд). Сразу после старта VM `helm upgrade` не запускайте: пока
webhook оператора cnpg не поднялся, API отклоняет изменения Cluster.

## Удалить всё

```bash
helm -n cats uninstall cats                                          # только приложение и БД
limactl delete -f hw3-k3s-server hw3-k3s-worker1 hw3-k3s-worker2     # VM целиком
rm ~/.kube/hw3-k3s.yaml
```
