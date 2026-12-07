# ДЗ 3: Kubernetes (20 баллов, +10 за k3s/полноценный кубер, дедлайн 25.11)

## Задание
- Найти любое приложение
- Задеплоить с помощью k3s, minikube или полноценного кубера (за k3s/кубер **+10 баллов**)

## Что должно быть
- **cnpg**: мастер и реплика (1 или 2)
- **бэкапы**
- **helm**
- **несколько инстансов приложения**

## Материалы
- Манифесты и bash-скрипты с пары: https://github.com/yulyaaamih/cats/tree/main/manifests/demo
- Инструкция: `../../ChatExport_11-311, 312 devops course_2/files/798552_cnpg.pdf`
- Презентация по k8s: `../../ChatExport_11-311, 312 devops course_2/files/796926_kubernetes 11-311, 312.pdf`

## Краткий конспект инструкции cnpg (k3s)
1. 3 VM: k3s-admin, k3s-worker1, k3s-worker2; ssh-ключ хоста на сервер
2. На сервере: `curl -sfL https://get.k3s.io | sh -`, токен в `/var/lib/rancher/k3s/server/node-token`
3. На воркерах: `curl -sfL https://get.k3s.io | K3S_URL=https://$SERVER_IP:6443 K3S_TOKEN=$K3S_TOKEN sh -`
4. Лейблы: `sudo kubectl label node k3s-worker{1,2} node-role.kubernetes.io/worker=worker`
5. Подключение хоста: `sh configure.sh`
6. cnpg: `brew install kubectl-cnpg`, `kubectl cnpg install generate | kubectl apply --server-side -f -`,
   `kubectl rollout status deployment -n cnpg-system cnpg-controller-manager`
7. Кластер: `kubectl apply -f pg-cluster.yaml` (секцию plugins сначала закомментировать)
8. Бэкапы: раскомментировать plugins, `sh backup.sh`,
   `kubectl cnpg backup pg-demo -m plugin --plugin-name barman-cloud.cloudnative-pg.io`, `kubectl get backups -w`
9. Восстановление: `kubectl delete cluster pg-demo` → `kubectl apply -f pg-restored.yaml` → проверить данные
