# ДЗ 5: Terraform (VM на libvirt) + Ansible (nginx)

Условие: [TASK.md](TASK.md). Terraform создаёт VM в libvirt (провайдер `dmacvicar/libvirt` 0.8.3,
как у преподавателя), а ansible ставит в неё nginx со своей страницей. Страница показывает
hostname, IP, ОС и архитектуру VM.

## Структура

```
hw5-terraform-ansible/
├── terraform/
│   ├── versions.tf               # провайдеры libvirt 0.8.3 и local
│   ├── variables.tf              # все параметры (имя VM, образ, ресурсы, архитектура, jump-хосты)
│   ├── main.tf                   # диск (CoW поверх образа), cloud-init (ubuntu + ключ + sudo), VM, inventory
│   ├── outputs.tf                # IP VM, путь к inventory
│   ├── terraform.tfvars.example  # сценарий A: сервер преподавателя (x86_64)
│   ├── lima.tfvars.example       # сценарий B: локально на Mac (arm64 внутри lima)
│   └── templates/
│       └── cdrom-scsi.xsl        # только для aarch64: cloud-init ISO на SCSI вместо IDE
├── ansible/
│   ├── ansible.cfg
│   ├── nginx.yml                 # плейбук: nginx, сайт, проверка ответа 200
│   ├── inventory.yml             # генерирует terraform (в .gitignore)
│   └── templates/
│       ├── index.html.j2
│       └── site.conf.j2
└── lima/libvirt-host.yaml        # lima-VM с libvirt/KVM для сценария B
```

Как это работает:
- Terraform ходит в libvirt через ssh-туннель до сокета `/var/run/libvirt/libvirt-sock`.
  В обоих сценариях адрес один и тот же: `qemu+tcp://localhost:16509/system`.
- Все ресурсы в libvirt называются по `vm_name`: домен `<vm_name>`, диск `<vm_name>.qcow2`,
  ISO `<vm_name>-init.iso`. Libvirt на сервере преподавателя общий для всей группы, поэтому
  имя должно быть уникальным.
- После `apply` terraform пишет `ansible/inventory.yml`: IP VM, пользователь `ubuntu`, ключ
  и `ansible_ssh_common_args` с маршрутом через jump-хосты. IP вручную копировать не нужно.
- Разница между x86_64 (сервер) и arm64 (Mac) задаётся в tfvars, а `main.tf` один:
  `arch` (для aarch64 машина `virt` выбирается сама), `firmware`, `cpu_mode`, источник образа.

Что нужно на Mac: `terraform`, `ansible`, `mkisofs` (из него terraform собирает cloud-init ISO)
и ssh-ключ. Для сценария B ещё `lima`.

```bash
brew install terraform ansible cdrtools    # для сценария B ещё: brew install lima
ls ~/.ssh/id_ed25519.pub || ssh-keygen -t ed25519   # или укажите свой ключ в ssh_public_key_path
```

## Сценарий A: сервер преподавателя

Libvirt работает на `student@10.10.0.17`, туда пускают через `jump@168.113.195.7`. Публичный
ключ нужно заранее отправить преподавателю. В pool `default` уже лежит образ `ubuntu-noble.qcow2`.

```bash
# 1. Терминал 1: туннель до libvirt (держать открытым)
ssh -N -L 16509:/var/run/libvirt/libvirt-sock -J jump@168.113.195.7 student@10.10.0.17

# 2. Терминал 2: VM
cd terraform
cp terraform.tfvars.example terraform.tfvars   # поменять vm_name на свой, проверить путь к ключу
terraform init
terraform apply                                # выведет ip и запишет ../ansible/inventory.yml

# 3. nginx
cd ../ansible
ansible-playbook nginx.yml
ansible-playbook nginx.yml                     # повторный прогон: changed=0

# 4. Показать страницу: туннель до nginx в VM, затем открыть http://localhost:8080
ssh -N -L 8080:$(terraform -chdir=../terraform output -raw ip):80 -J jump@168.113.195.7 student@10.10.0.17
curl http://localhost:8080/
```

## Сценарий B: локально на Mac (Apple Silicon)

На macOS libvirt с KVM не работает, поэтому он запускается внутри lima-VM (Ubuntu 24.04,
`vmType: vz`, `nestedVirtualization: true`). На M3 и новее в ней есть `/dev/kvm`, и вложенная
VM работает с аппаратным ускорением. Хост arm64, поэтому гость тоже arm64: UEFI, машина `virt`,
cloud-образ Ubuntu arm64.

```bash
# 1. Lima-VM с libvirt. Первый запуск занимает около 5 минут, потом limactl start hw5-libvirt
limactl start --name=hw5-libvirt ./lima/libvirt-host.yaml
limactl shell hw5-libvirt -- ls -l /dev/kvm          # должен быть

# 2. Терминал 1: туннель до libvirt (держать открытым).
#    ControlMaster=no нужен, чтобы сессия открылась заново и получила группу libvirt.
ssh -F ~/.lima/hw5-libvirt/ssh.config -o ControlMaster=no -o ControlPath=none \
  -N -L 16509:/var/run/libvirt/libvirt-sock lima-hw5-libvirt

# 3. Терминал 2: VM (terraform сам скачает arm64 cloud-образ, около 600 МБ)
cd terraform
cp lima.tfvars.example terraform.tfvars              # при необходимости поправить ssh_public_key_path
terraform init
terraform apply

# 4. nginx (ansible ходит в VM через lima-VM, см. ansible_ssh_common_args)
cd ../ansible
ansible-playbook nginx.yml
ansible-playbook nginx.yml                           # changed=0

# 5. Показать страницу на http://localhost:8080
ssh -F ~/.lima/hw5-libvirt/ssh.config -o ControlMaster=no -o ControlPath=none \
  -N -L 8080:$(terraform -chdir=../terraform output -raw ip):80 lima-hw5-libvirt
curl http://localhost:8080/
```

Если первый запуск lima-VM упал на `apt-get` (сеть или прокси), выполните
`limactl stop hw5-libvirt && limactl start hw5-libvirt`: провижининг запустится заново,
он идемпотентный.

Если в lima-VM нет `/dev/kvm` (чип M1 или M2), в `terraform.tfvars` поставьте
`domain_type = "qemu"` и `cpu_mode = "max"`. Тогда процессор будет эмулироваться программно:
это работает, но VM загружается в разы дольше.

Если на Mac включён системный прокси, lima передаёт его внутрь VM. Тогда `curl` до VM изнутри
lima-VM запускайте с `--noproxy '*'`.

## Удаление

```bash
cd terraform && terraform destroy      # VM, её диск и ISO (в сценарии B ещё скачанный образ)
limactl stop hw5-libvirt               # сценарий B: остановить lima-VM (limactl delete — удалить совсем)
```

## Почему так сделано

- **Провайдер 0.8.3, как у преподавателя.** В 0.9.x схема ресурсов другая, конфиг
  с её сервером не совпал бы.
- **Cloud-init ISO на aarch64.** Провайдер 0.8.3 всегда подключает ISO как IDE CD-ROM, а у
  машины `virt` IDE-контроллера нет. Поэтому для `arch = "aarch64"` включается XSLT
  (`templates/cdrom-scsi.xsl`), который переносит CD-ROM на SCSI.
- **Явная UEFI-прошивка на aarch64.** Без неё libvirt выбирает прошивку сам, и следующий
  `terraform plan` хочет пересоздать VM.
- **Сеть в cloud-init задана по имени интерфейса** (`en*`), а не по MAC, как cloud-init делает
  по умолчанию. Если VM пересоздаётся со старым диском и новым MAC, сеть всё равно поднимется.
- **AppArmor в lima-VM.** Профиль, который libvirt генерирует для VM, не пускает qemu к
  backing-образу диска. В `lima/libvirt-host.yaml` qemu разрешён каталог пула
  `/var/lib/libvirt/images`, сам AppArmor остаётся включённым.
- **Host key VM не проверяется.** VM пересоздаётся на каждый `apply` с новым ключом, поэтому
  terraform пишет в inventory `StrictHostKeyChecking=no` только для неё. Jump-хосты при этом
  проверяются по `~/.ssh/known_hosts` как обычно.
- **Плейбук идемпотентный.** Повторный запуск даёт `changed=0`. Перед reload nginx
  выполняется `nginx -t`, в конце плейбук проверяет, что страница отдаёт 200.
