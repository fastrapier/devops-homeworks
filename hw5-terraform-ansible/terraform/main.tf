locals {
  ssh_public_key = trimspace(file(pathexpand(var.ssh_public_key_path)))
  vm_ip          = libvirt_domain.vm.network_interface[0].addresses[0]

  # Машина virt (aarch64) без IDE-контроллера: для неё же нужен XSLT ниже.
  machine = var.arch == "aarch64" ? "virt" : null

  # Ключ VM меняется при каждом пересоздании, поэтому для неё (и только для неё)
  # host key не проверяем. Jump-хосты эти опции не получают и проверяются как обычно.
  ansible_ssh_common_args = trimspace("-o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null ${var.ansible_ssh_common_args}")
}

# Базовый образ из интернета (локальный режим). На сервере преподавателя не создаётся:
# там берём уже лежащий в pool образ по имени.
resource "libvirt_volume" "base" {
  count = var.base_image_url == null ? 0 : 1

  name   = "${var.vm_name}-base.qcow2"
  pool   = var.pool
  source = var.base_image_url
  format = "qcow2"
}

# Диск VM: copy-on-write поверх базового образа.
resource "libvirt_volume" "disk" {
  name             = "${var.vm_name}.qcow2"
  pool             = var.pool
  base_volume_id   = one(libvirt_volume.base[*].id)
  base_volume_name = var.base_volume_name
  base_volume_pool = var.base_volume_name == null ? null : var.pool
  size             = var.disk_size_gib * 1024 * 1024 * 1024

  lifecycle {
    precondition {
      condition     = (var.base_volume_name == null) != (var.base_image_url == null)
      error_message = "Задайте ровно одно из base_volume_name и base_image_url."
    }
  }
}

# ISO с cloud-init собирается на машине, где запущен terraform (нужен mkisofs).
resource "libvirt_cloudinit_disk" "init" {
  name = "${var.vm_name}-init.iso"
  pool = var.pool
  user_data = "#cloud-config\n${yamlencode({
    hostname   = var.vm_name
    ssh_pwauth = false
    users = [{
      name                = "ubuntu"
      sudo                = "ALL=(ALL) NOPASSWD:ALL"
      shell               = "/bin/bash"
      ssh_authorized_keys = [local.ssh_public_key]
    }]
  })}"
  # Сеть по имени интерфейса, а не по MAC (как делает cloud-init по умолчанию):
  # если VM пересоздаётся со старым диском и новым MAC, сеть всё равно поднимется.
  network_config = yamlencode({
    version   = 2
    ethernets = { primary = { match = { name = "en*" }, dhcp4 = true } }
  })
}

resource "libvirt_domain" "vm" {
  name    = var.vm_name
  type    = var.domain_type
  arch    = var.arch
  machine = local.machine
  vcpu    = var.vcpu
  memory  = var.memory_mib

  firmware = var.firmware

  cloudinit = libvirt_cloudinit_disk.init.id

  dynamic "cpu" {
    for_each = var.cpu_mode == null ? [] : [var.cpu_mode]
    content {
      mode = cpu.value
    }
  }

  disk {
    volume_id = libvirt_volume.disk.id
  }

  network_interface {
    network_name   = var.network_name
    wait_for_lease = true
  }

  console {
    type        = "pty"
    target_port = "0"
  }

  # Провайдер 0.8.3 вешает cloud-init ISO на IDE, см. templates/cdrom-scsi.xsl.
  dynamic "xml" {
    for_each = local.machine == "virt" ? [1] : []
    content {
      xslt = file("${path.module}/templates/cdrom-scsi.xsl")
    }
  }
}

# Inventory для ansible: IP новой VM и как до неё добраться через jump-хосты.
resource "local_file" "ansible_inventory" {
  filename        = "${path.module}/../ansible/inventory.yml"
  file_permission = "0644"
  content = yamlencode({
    all = {
      children = {
        webservers = {
          hosts = {
            (var.vm_name) = {
              ansible_host                 = local.vm_ip
              ansible_user                 = "ubuntu"
              ansible_ssh_private_key_file = trimsuffix(pathexpand(var.ssh_public_key_path), ".pub")
              ansible_ssh_common_args      = local.ansible_ssh_common_args
            }
          }
        }
      }
    }
  })
}
