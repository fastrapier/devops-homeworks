#!/usr/bin/env bash
# Демо 3: восстановление из бэкапа в новый кластер и сверка данных.
source "$(dirname "$0")/common.sh"
restored="$PG_CLUSTER-restore"

# Новый Cluster из последнего base backup + WAL в MinIO. Образ берём у исходного кластера:
# восстанавливать можно только в ту же major-версию PostgreSQL. Архив WAL у нового
# кластера не включён (нет .spec.plugins), поэтому архив исходного он не трогает.
step "Создаём кластер $restored из бэкапа $PG_CLUSTER в MinIO"
image=$(kubectl -n "$NS" get cluster "$PG_CLUSTER" -o jsonpath='{.spec.imageName}')
kubectl apply -f - <<YAML
apiVersion: postgresql.cnpg.io/v1
kind: Cluster
metadata:
  name: $restored
  namespace: $NS
spec:
  instances: 1 # для проверки данных хватит одного инстанса
  imageName: $image
  storage:
    size: 1Gi
  bootstrap:
    recovery:
      source: origin
  externalClusters:
    - name: origin
      plugin:
        name: barman-cloud.cloudnative-pg.io
        parameters:
          barmanObjectName: $PG_CLUSTER-store # ObjectStore из helm-чарта
          serverName: $PG_CLUSTER # каталог исходного кластера в бакете
YAML
kubectl -n "$NS" wait "cluster/$restored" --for=condition=Ready --timeout=600s

query='SELECT id, name, age FROM cats ORDER BY id'
step "Котики в исходном кластере $PG_CLUSTER"
pg_query "$PG_CLUSTER" "$query"
step "Котики в восстановленном кластере $restored"
pg_query "$restored" "$query"

echo "Удалить восстановленный кластер: kubectl -n $NS delete cluster $restored"
