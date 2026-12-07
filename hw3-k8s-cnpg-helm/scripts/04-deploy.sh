#!/usr/bin/env bash
# Ставит (или обновляет) helm-релиз: cats-api + cnpg Cluster + ObjectStore + ScheduledBackup.
# Доп. аргументы передаются в helm, например: ./scripts/04-deploy.sh --set replicaCount=2
source "$(dirname "$0")/common.sh"

# ObjectStore берёт креды S3 из своего namespace: копируем сюда секрет MinIO.
step "namespace $NS и креды MinIO"
kubectl create namespace "$NS" --dry-run=client -o yaml | kubectl apply -f -
kubectl -n minio get secret minio-creds -o json |
  jq --arg ns "$NS" '{apiVersion, kind, type, data, metadata: {name: .metadata.name, namespace: $ns}}' |
  kubectl apply -f -

step "helm upgrade --install $RELEASE"
helm upgrade --install "$RELEASE" "$HW3_DIR/chart" -n "$NS" --set postgres.clusterName="$PG_CLUSTER" "$@"

step "ждём PostgreSQL ($PG_CLUSTER) и приложение"
kubectl -n "$NS" wait cluster "$PG_CLUSTER" --for=condition=Ready --timeout=600s
kubectl -n "$NS" rollout status deploy/"$RELEASE-api" --timeout=300s

kubectl -n "$NS" get pods -o wide -L cnpg.io/instanceRole
