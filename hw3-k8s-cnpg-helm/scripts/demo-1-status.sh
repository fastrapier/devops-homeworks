#!/usr/bin/env bash
# Демо 1: узлы k3s, поды приложения на разных узлах, роли инстансов PostgreSQL.
source "$(dirname "$0")/common.sh"

step "Узлы кластера"
kubectl get nodes -o wide

step "helm-релиз"
helm -n "$NS" list

step "Поды cats-api: по одному на узел"
kubectl -n "$NS" get pods -l app.kubernetes.io/name=cats-api -o wide

step "Инстансы PostgreSQL: 1 primary + 2 replica на разных узлах"
kubectl -n "$NS" get pods -l "cnpg.io/cluster=$PG_CLUSTER" -o wide -L cnpg.io/instanceRole

step "kubectl cnpg status"
kubectl cnpg status -n "$NS" "$PG_CLUSTER"

step "Бэкапы"
kubectl -n "$NS" get scheduledbackups,backups
