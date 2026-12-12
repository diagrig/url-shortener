output "app_url" {
  description = "Open this in a browser after the first pipeline run"
  value       = "http://${azurerm_public_ip.ip.ip_address}"
}

output "public_ip_address" {
  value = azurerm_public_ip.ip.ip_address
}

output "resource_group_name" {
  description = "Put this into the GitHub variable AZURE_RESOURCE_GROUP"
  value       = azurerm_resource_group.rg.name
}

output "vm_name" {
  description = "Put this into the GitHub variable AZURE_VM_NAME"
  value       = azurerm_linux_virtual_machine.vm.name
}
