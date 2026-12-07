output "ip" {
  description = "IP VM в сети libvirt."
  value       = local.vm_ip
}

output "ansible_inventory" {
  description = "Сгенерированный inventory для ansible."
  value       = abspath(local_file.ansible_inventory.filename)
}
