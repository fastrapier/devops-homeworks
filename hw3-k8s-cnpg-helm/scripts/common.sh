# shellcheck shell=bash disable=SC2034  # библиотека для source: переменные используются в других скриптах
# Общие настройки для скриптов ДЗ 3. Подключается через source, сам по себе не запускается.
set -euo pipefail

HW3_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Отдельный kubeconfig вне репозитория (в нём ключ администратора кластера):
# ~/.kube/config и текущий контекст пользователя не трогаем.
export KUBECONFIG="$HOME/.kube/hw3-k3s.yaml"

SERVER=hw3-k3s-server
WORKERS=(hw3-k3s-worker1 hw3-k3s-worker2)
NODES=("$SERVER" "${WORKERS[@]}")
API_PORT=16443 # порт API k3s на 127.0.0.1 хоста (lima пробрасывает его в server:6443)

NS=cats            # namespace приложения и кластера PostgreSQL
RELEASE=cats       # имя helm-релиза
PG_CLUSTER=cats-db # имя cnpg Cluster, 04-deploy.sh передаёт его в чарт (postgres.clusterName)

# Версии закреплены. Брали последние релизы, которым на момент написания (декабрь 2026)
# было не меньше двух недель.
K3S_VERSION=v1.37.2+k3s1
CERT_MANAGER_VERSION=v1.21.3
CNPG_VERSION=1.30.2
BARMAN_PLUGIN_VERSION=v0.16.0

# retry <попыток> <команда...>: сеть до GitHub и реестров иногда моргает.
retry() {
  local n=$1 i
  shift
  for ((i = 1; i <= n; i++)); do
    "$@" && return 0
    echo "попытка $i/$n не удалась: $*" >&2
    sleep 5
  done
  return 1
}

# vm_ip <vm>: адрес VM в сети user-v2 (интерфейс eth0).
vm_ip() {
  limactl shell "$1" -- ip -4 -o addr show eth0 | awk '{split($4, a, "/"); print a[1]}'
}

step() { printf '\n\033[1;34m==> %s\033[0m\n' "$*"; }

# --- для демо-скриптов ---
LOCAL_PORT=8080

# api_port_forward: port-forward svc/cats-api -> localhost:$LOCAL_PORT до конца скрипта.
api_port_forward() {
  kubectl -n "$NS" port-forward "svc/$RELEASE-api" "$LOCAL_PORT:80" >/dev/null &
  PF_PID=$!
  trap 'kill "$PF_PID" 2>/dev/null' EXIT
  until api /healthz >/dev/null 2>&1; do sleep 1; done
}

# api <путь> [аргументы curl]: запрос к cats-api через port-forward (мимо прокси хоста).
api() {
  local path=$1
  shift
  curl -sS --fail-with-body --noproxy '*' -m 5 "http://localhost:$LOCAL_PORT$path" "$@"
}

# pg_query <cluster> <sql>: запрос в базу app на primary кластера.
pg_query() { kubectl cnpg psql -n "$NS" "$1" -t=false -i=false -- -d app -c "$2"; }
