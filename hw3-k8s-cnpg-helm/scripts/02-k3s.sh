#!/usr/bin/env bash
# Ставит k3s: сначала server, потом workers с его токеном; вешает лейблы и
# сохраняет kubeconfig в ~/.kube/hw3-k3s.yaml.
source "$(dirname "$0")/common.sh"

# install_k3s <vm> <config.yaml>: кладёт /etc/rancher/k3s/config.yaml и запускает установщик.
# node-ip задан явно, чтобы узлы гарантированно анонсировали адрес из user-v2,
# node-name — чтобы узел назывался как VM (иначе k3s берёт hostname lima-<vm>).
install_k3s() {
  local vm=$1 config=$2
  if limactl shell "$vm" -- systemctl is-active --quiet k3s k3s-agent 2>/dev/null; then
    echo "$vm: k3s уже установлен"
    return
  fi
  printf '%s\n' "$config" | limactl shell "$vm" -- sudo install -D -m 600 /dev/stdin /etc/rancher/k3s/config.yaml
  local mode=server
  [[ $vm == "$SERVER" ]] || mode=agent
  retry 3 limactl shell "$vm" -- sh -c \
    "curl -sfL https://get.k3s.io | sudo INSTALL_K3S_VERSION='$K3S_VERSION' INSTALL_K3S_EXEC='$mode' sh -"
}

step "k3s server на $SERVER"
server_ip=$(vm_ip "$SERVER")
install_k3s "$SERVER" "node-name: $SERVER
node-ip: $server_ip
disable: [traefik] # ingress не нужен, к приложению ходим через port-forward
tls-san: [127.0.0.1]"

token=$(limactl shell "$SERVER" -- sudo cat /var/lib/rancher/k3s/server/node-token)

step "k3s agent на ${WORKERS[*]} (параллельно)"
pids=()
for vm in "${WORKERS[@]}"; do
  config="server: https://$server_ip:6443
token: $token
node-name: $vm
node-ip: $(vm_ip "$vm")"
  install_k3s "$vm" "$config" &
  pids+=($!)
done
for pid in "${pids[@]}"; do wait "$pid"; done

step "kubeconfig -> $KUBECONFIG"
mkdir -p "$(dirname "$KUBECONFIG")"
(umask 077; limactl shell "$SERVER" -- sudo cat /etc/rancher/k3s/k3s.yaml |
  sed -e "s#https://127.0.0.1:6443#https://127.0.0.1:$API_PORT#" -e 's/: default$/: hw3-k3s/' > "$KUBECONFIG")

retry 24 kubectl get --raw /readyz >/dev/null
for vm in "${WORKERS[@]}"; do
  kubectl wait --for=create node/"$vm" --timeout=300s
  kubectl label node "$vm" node-role.kubernetes.io/worker=worker --overwrite
done
kubectl wait node --all --for=condition=Ready --timeout=300s
kubectl get nodes -o wide
