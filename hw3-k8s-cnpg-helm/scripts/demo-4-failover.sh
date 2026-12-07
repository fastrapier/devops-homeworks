#!/usr/bin/env bash
# Демо 4: удаляем под primary -> cnpg промоутит реплику, приложение продолжает отвечать.
source "$(dirname "$0")/common.sh"
api_port_forward

current_primary() { kubectl -n "$NS" get cluster "$PG_CLUSTER" -o jsonpath='{.status.currentPrimary}'; }

old=$(current_primary)
step "Удаляем под primary: $old"
kubectl -n "$NS" get pods -l "cnpg.io/cluster=$PG_CLUSTER" -L cnpg.io/instanceRole
kubectl -n "$NS" delete pod "$old" --wait=false

# Печатаем строку, только когда меняется primary или ответ приложения.
prev=
for ((t = 1; t <= 180; t++)); do
  new=$(current_primary)
  code=$(api /cats -o /dev/null -w '%{http_code}' 2>/dev/null || true)
  state="primary=$new, GET /cats -> $code"
  [[ $state != "$prev" ]] && echo "${t}s: $state"
  prev=$state
  [[ $new != "$old" && $code == 200 ]] && break
  sleep 1
done

step "Запись после failover"
api /cats -X POST -d '{"name":"Failover","age":0}'
echo
kubectl -n "$NS" wait "cluster/$PG_CLUSTER" --for=condition=Ready --timeout=300s
kubectl -n "$NS" get pods -l "cnpg.io/cluster=$PG_CLUSTER" -o wide -L cnpg.io/instanceRole
