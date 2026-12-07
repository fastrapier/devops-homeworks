#!/usr/bin/env bash
# Создаёт (или запускает остановленные) три lima-VM: k3s server и два worker.
source "$(dirname "$0")/common.sh"

pids=()
for vm in "${NODES[@]}"; do
  status=$(limactl list --format '{{.Status}}' "$vm" 2>/dev/null || true)
  case "$status" in
    Running) echo "$vm уже запущена"; continue ;;
    Stopped) limactl start --tty=false "$vm" & ;;
    *)
      # Только у server пробрасываем API k3s на хост (правило встаёт перед "ignore всё").
      set_expr=.
      if [[ $vm == "$SERVER" ]]; then
        set_expr=".portForwards = [{\"guestPort\": 6443, \"hostIP\": \"127.0.0.1\", \"hostPort\": $API_PORT}] + .portForwards"
      fi
      limactl start --tty=false --name="$vm" --set "$set_expr" "$HW3_DIR/lima/k3s-node.yaml" &
      ;;
  esac
  pids+=($!)
done
# ${a[@]+...}: в bash 3.2 пустой массив под set -u иначе даёт "unbound variable".
for pid in ${pids[@]+"${pids[@]}"}; do wait "$pid"; done

for vm in "${NODES[@]}"; do echo "$vm: $(vm_ip "$vm")"; done
