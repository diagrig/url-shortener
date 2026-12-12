variable "subscription_id" {
  description = "Azure subscription ID (az account show --query id -o tsv)"
  type        = string
}

variable "image_repository" {
  description = "Container image repository the pipeline pushes to, lowercase. Example: ghcr.io/<github-user>/<repo-name>"
  type        = string
}

variable "location" {
  description = "Azure region. Students' subscriptions are often limited to certain regions; change if provisioning is refused."
  type        = string
  default     = "westeurope"
}

variable "prefix" {
  description = "Name prefix for all resources"
  type        = string
  default     = "shortener"
}

variable "vm_size" {
  description = "VM size. Standard_B1s is cheap (~1 vCPU, 1 GB RAM) and enough for this app."
  type        = string
  default     = "Standard_B1s"
}

variable "admin_username" {
  description = "Linux admin user on the VM"
  type        = string
  default     = "azureuser"
}

variable "admin_ssh_public_key_path" {
  description = "Path to your SSH PUBLIC key (create one with: ssh-keygen -t ed25519). Needed by Azure to create the VM."
  type        = string
  default     = "~/.ssh/id_ed25519.pub"
}

variable "ssh_allowed_cidr" {
  description = "Optional: your own public IP as CIDR (e.g. 203.0.113.7/32) to allow SSH for debugging. Empty = port 22 stays CLOSED (default, most secure)."
  type        = string
  default     = ""
}
