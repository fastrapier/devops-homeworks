#!/usr/bin/env bash
# Платформа под приложение: cert-manager, оператор CloudNativePG, плагин barman-cloud
# (бэкапы в S3) и MinIO с бакетом backups. Ставит CRD, поэтому идёт до helm install.
source "$(dirname "$0")/common.sh"

step "cert-manager $CERT_MANAGER_VERSION (нужен плагину barman-cloud для TLS)"
retry 3 kubectl apply -f "https://github.com/cert-manager/cert-manager/releases/download/$CERT_MANAGER_VERSION/cert-manager.yaml"

# То же, что kubectl cnpg install generate, только версия манифеста закреплена явно.
step "CloudNativePG $CNPG_VERSION"
retry 3 kubectl apply --server-side -f \
  "https://github.com/cloudnative-pg/cloudnative-pg/releases/download/v$CNPG_VERSION/cnpg-$CNPG_VERSION.yaml"

# MinIO ни от чего выше не зависит: применяем сразу, ждём в конце.
step "MinIO"
kubectl create namespace minio --dry-run=client -o yaml | kubectl apply -f -
# Креды генерируются один раз и дальше только переиспользуются.
if ! kubectl -n minio get secret minio-creds >/dev/null 2>&1; then
  kubectl -n minio create secret generic minio-creds \
    --from-literal=ACCESS_KEY_ID="backup-$(openssl rand -hex 4)" \
    --from-literal=ACCESS_SECRET_KEY="$(openssl rand -hex 24)"
fi
kubectl apply -f "$HW3_DIR/manifests/minio.yaml"

# Плагин ставится в namespace оператора. Первые попытки могут упасть, пока webhook
# cert-manager не начал принимать Certificate/Issuer, поэтому повторяем.
step "плагин barman-cloud $BARMAN_PLUGIN_VERSION"
kubectl -n cert-manager rollout status deploy/cert-manager-webhook --timeout=300s
retry 12 kubectl apply -f \
  "https://github.com/cloudnative-pg/plugin-barman-cloud/releases/download/$BARMAN_PLUGIN_VERSION/manifest.yaml"

step "ждём готовности"
kubectl -n cnpg-system rollout status deploy/cnpg-controller-manager --timeout=300s
kubectl -n cnpg-system rollout status deploy/barman-cloud --timeout=300s
kubectl -n minio rollout status deploy/minio --timeout=300s
kubectl -n minio wait job/minio-create-bucket --for=condition=complete --timeout=300s
kubectl get pods -n cert-manager
kubectl get pods -n cnpg-system
kubectl get pods -n minio
