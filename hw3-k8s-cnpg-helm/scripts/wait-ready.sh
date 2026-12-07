#!/usr/bin/env bash
# Ждёт, пока кластер после запуска VM снова обслуживает запросы: все поды Ready
# и cats-api отвечает на /readyz (а /readyz пингует базу, значит primary тоже жив).
# Сразу после загрузки у подов ещё виден старый статус, поэтому проверяем и реальный ответ.
source "$(dirname "$0")/common.sh"

retry 30 kubectl get --raw /readyz >/dev/null
for ((t = 0; t < 600; t += 5)); do
  not_ready=$(kubectl get pods -A --field-selector=status.phase!=Succeeded -o json |
    jq '[.items[] | select(any(.status.conditions[]?; .type == "Ready" and .status == "True") | not)] | length')
  # Запрос к сервису через прокси API-сервера: port-forward не нужен.
  if [[ $not_ready == 0 ]] &&
    kubectl get --raw "/api/v1/namespaces/$NS/services/$RELEASE-api:80/proxy/readyz" >/dev/null 2>&1; then
    echo "кластер готов через ${t}s"
    kubectl -n "$NS" get pods -o wide -L cnpg.io/instanceRole
    exit 0
  fi
  echo "${t}s: подов не Ready: $not_ready"
  sleep 5
done
echo "кластер не поднялся за 10 минут" >&2
exit 1
