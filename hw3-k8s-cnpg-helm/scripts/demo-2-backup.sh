#!/usr/bin/env bash
# Демо 2: котики через API -> ручной бэкап -> base backup и WAL в MinIO.
source "$(dirname "$0")/common.sh"
api_port_forward

step "Создаём котиков через API (port-forward svc/$RELEASE-api)"
for cat in '{"name":"Murzik","age":3}' '{"name":"Barsik","age":5}' '{"name":"Snezhok","age":1}'; do
  api /cats -X POST -d "$cat"
  echo
done
api /cats | jq .

step "Ручной бэкап"
backup="$PG_CLUSTER-manual-$(date +%Y%m%d%H%M%S)"
kubectl cnpg backup -n "$NS" "$PG_CLUSTER" --backup-name "$backup" \
  -m plugin --plugin-name barman-cloud.cloudnative-pg.io
kubectl -n "$NS" wait "backup/$backup" --for=jsonpath='{.status.phase}'=completed --timeout=300s
kubectl -n "$NS" get backups

step "Бакет backups в MinIO: base backup и архив WAL"
kubectl -n minio exec deploy/minio -- sh -c '
  export MC_CONFIG_DIR=/tmp/mc MC_HOST_s3="http://$MINIO_ROOT_USER:$MINIO_ROOT_PASSWORD@localhost:9000"
  echo "--- base/"; mc ls s3/backups/'"$PG_CLUSTER"'/base/
  echo "--- wals/ (последние)"; mc ls --recursive s3/backups/'"$PG_CLUSTER"'/wals/ | tail -n 5'
