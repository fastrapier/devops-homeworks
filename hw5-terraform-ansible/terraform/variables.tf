variable "libvirt_uri" {
  description = "Адрес libvirt. По умолчанию — локальный конец ssh-туннеля до /var/run/libvirt/libvirt-sock."
  type        = string
  default     = "qemu+tcp://localhost:16509/system"
}

variable "vm_name" {
  description = "Имя VM и префикс всех ресурсов в libvirt (диск, ISO). На общем сервере должно быть уникальным."
  type        = string

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{1,30}$", var.vm_name))
    error_message = "vm_name: латиница в нижнем регистре, цифры и дефис, 2–31 символ, начинается с буквы."
  }
}

variable "pool" {
  description = "Storage pool libvirt для дисков VM и cloud-init ISO."
  type        = string
  default     = "default"
}

variable "network_name" {
  description = "Сеть libvirt, к которой подключается VM."
  type        = string
  default     = "default"
}

# Базовый образ задаётся ровно одним из двух способов.
variable "base_volume_name" {
  description = "Имя готового образа в pool (так на сервере преподавателя: ubuntu-noble.qcow2)."
  type        = string
  default     = null
}

variable "base_image_url" {
  description = "URL cloud-образа: terraform скачает его и загрузит в pool как <vm_name>-base.qcow2."
  type        = string
  default     = null
}

variable "ssh_public_key_path" {
  description = "Публичный ssh-ключ, который cloud-init положит пользователю ubuntu."
  type        = string
  default     = "~/.ssh/id_ed25519.pub"
}

variable "vcpu" {
  description = "Число vCPU."
  type        = number
  default     = 1
}

variable "memory_mib" {
  description = "Память VM, МиБ."
  type        = number
  default     = 1024
}

variable "disk_size_gib" {
  description = "Размер диска VM, ГиБ (cloud-init сам расширит раздел)."
  type        = number
  default     = 10
}

variable "arch" {
  description = "Архитектура гостя: null — как у хоста libvirt (x86_64 на сервере преподавателя), aarch64 — для Apple Silicon (машина virt)."
  type        = string
  default     = null

  validation {
    condition     = var.arch == null ? true : contains(["x86_64", "aarch64"], var.arch)
    error_message = "arch: null, x86_64 или aarch64."
  }
}

variable "firmware" {
  description = "Путь к UEFI-прошивке на хосте libvirt: null — BIOS (x86_64). Для aarch64 задаём явно, иначе libvirt выберет прошивку сам и terraform увидит дрейф."
  type        = string
  default     = null
}

variable "domain_type" {
  description = "Тип домена: kvm (аппаратная виртуализация) или qemu (программная эмуляция TCG, медленно)."
  type        = string
  default     = "kvm"

  validation {
    condition     = contains(["kvm", "qemu"], var.domain_type)
    error_message = "domain_type: kvm или qemu."
  }
}

variable "cpu_mode" {
  description = "Режим CPU: null — по умолчанию libvirt; host-passthrough нужен для вложенного KVM на ARM."
  type        = string
  default     = null
}

variable "ansible_ssh_common_args" {
  description = "Доп. аргументы ssh для ansible: как добраться до VM через jump-хосты (попадут в inventory)."
  type        = string
  default     = ""
}
