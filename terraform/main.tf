# ---------------------------------------------------------------------------
# Everything the application needs from the cloud, described as code.
# `terraform apply` makes Azure match this file. Running it again changes nothing
# unless the file (or Azure) changed -> it is repeatable ("idempotent").
# ---------------------------------------------------------------------------

# Generated once, kept in Terraform state, injected into the VM. Never in Git.
resource "random_password" "db" {
  length  = 24
  special = false # keep it URL-safe because it is placed inside a connection string
}

# A resource group is a folder for resources: delete it and everything inside goes away.
resource "azurerm_resource_group" "rg" {
  name     = "${var.prefix}-rg"
  location = var.location
}

resource "azurerm_virtual_network" "vnet" {
  name                = "${var.prefix}-vnet"
  address_space       = ["10.10.0.0/16"]
  location            = azurerm_resource_group.rg.location
  resource_group_name = azurerm_resource_group.rg.name
}

resource "azurerm_subnet" "subnet" {
  name                 = "${var.prefix}-subnet"
  resource_group_name  = azurerm_resource_group.rg.name
  virtual_network_name = azurerm_virtual_network.vnet.name
  address_prefixes     = ["10.10.1.0/24"]
}

# Static so the app URL does not change if the VM restarts.
resource "azurerm_public_ip" "ip" {
  name                = "${var.prefix}-ip"
  location            = azurerm_resource_group.rg.location
  resource_group_name = azurerm_resource_group.rg.name
  allocation_method   = "Static"
  sku                 = "Standard"
}

# Firewall. Only HTTP is open. The database port (5432) is not listed -> unreachable
# from the internet (and the DB container does not publish it on the VM either).
resource "azurerm_network_security_group" "nsg" {
  name                = "${var.prefix}-nsg"
  location            = azurerm_resource_group.rg.location
  resource_group_name = azurerm_resource_group.rg.name

  security_rule {
    name                       = "allow-http"
    priority                   = 100
    direction                  = "Inbound"
    access                     = "Allow"
    protocol                   = "Tcp"
    source_port_range          = "*"
    destination_port_range     = "80"
    source_address_prefix      = "*"
    destination_address_prefix = "*"
  }

  # Optional SSH, only from YOUR address, only if you set ssh_allowed_cidr.
  dynamic "security_rule" {
    for_each = var.ssh_allowed_cidr == "" ? [] : [var.ssh_allowed_cidr]
    content {
      name                       = "allow-ssh-from-admin"
      priority                   = 200
      direction                  = "Inbound"
      access                     = "Allow"
      protocol                   = "Tcp"
      source_port_range          = "*"
      destination_port_range     = "22"
      source_address_prefix      = security_rule.value
      destination_address_prefix = "*"
    }
  }
}

resource "azurerm_network_interface" "nic" {
  name                = "${var.prefix}-nic"
  location            = azurerm_resource_group.rg.location
  resource_group_name = azurerm_resource_group.rg.name

  ip_configuration {
    name                          = "internal"
    subnet_id                     = azurerm_subnet.subnet.id
    private_ip_address_allocation = "Dynamic"
    public_ip_address_id          = azurerm_public_ip.ip.id
  }
}

resource "azurerm_network_interface_security_group_association" "nic_nsg" {
  network_interface_id      = azurerm_network_interface.nic.id
  network_security_group_id = azurerm_network_security_group.nsg.id
}

resource "azurerm_linux_virtual_machine" "vm" {
  name                = "${var.prefix}-vm"
  location            = azurerm_resource_group.rg.location
  resource_group_name = azurerm_resource_group.rg.name
  size                = var.vm_size
  admin_username      = var.admin_username

  network_interface_ids           = [azurerm_network_interface.nic.id]
  disable_password_authentication = true

  admin_ssh_key {
    username   = var.admin_username
    public_key = file(pathexpand(var.admin_ssh_public_key_path))
  }

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Standard_LRS"
  }

  source_image_reference {
    publisher = "Canonical"
    offer     = "ubuntu-24_04-lts"
    sku       = "server"
    version   = "latest"
  }

  # cloud-init: runs once on first boot -> installs Docker, writes config (incl. Nginx), starts the DB.
  custom_data = base64encode(templatefile("${path.module}/cloud-init.yaml.tftpl", {
    db_password = random_password.db.result
    image_repo  = var.image_repository
    compose     = replace(file("${path.module}/../deploy/docker-compose.prod.yml"), "\r\n", "\n") # strip Windows CRLF
    deploy      = replace(file("${path.module}/../deploy/deploy.sh"), "\r\n", "\n")
    nginx_conf  = replace(file("${path.module}/../deploy/nginx/default.conf"), "\r\n", "\n")
  }))
}
