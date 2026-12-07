terraform {
  required_version = ">= 1.5"

  required_providers {
    # Та же версия, что у преподавателя: в 0.9.x схема ресурсов другая.
    libvirt = {
      source  = "dmacvicar/libvirt"
      version = "0.8.3"
    }
    local = {
      source  = "hashicorp/local"
      version = "~> 2.5"
    }
  }
}

provider "libvirt" {
  uri = var.libvirt_uri
}
