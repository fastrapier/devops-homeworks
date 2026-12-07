#!/usr/bin/env bash
# Останавливает VM кластера (не удаляет): сначала workers, потом server.
# Запустить снова: ./scripts/01-vms.sh
source "$(dirname "$0")/common.sh"
for vm in "${WORKERS[@]}" "$SERVER"; do
  [[ $(limactl list --format '{{.Status}}' "$vm") == Running ]] && limactl stop "$vm"
done
limactl list "${NODES[@]}"
