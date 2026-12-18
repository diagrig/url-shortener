output "app_url" {
  value = "https://${azurerm_linux_web_app.app.default_hostname}"
}

output "web_app_name" {
  value = azurerm_linux_web_app.app.name
}

output "resource_group" {
  value = azurerm_resource_group.rg.name
}

output "postgres_server" {
  value = azurerm_postgresql_flexible_server.db.fqdn
}
