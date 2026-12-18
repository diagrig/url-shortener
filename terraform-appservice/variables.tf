variable "subscription_id" {
  description = "Azure subscription ID (az account show --query id -o tsv)"
  type        = string
}

variable "location" {
  description = "Azure region (the same one that already works for you)"
  type        = string
  default     = "austriaeast"
}

variable "prefix" {
  description = "Name prefix"
  type        = string
  default     = "shortener-paas"
}

variable "image_name" {
  description = "Container image WITHOUT registry host and tag, lowercase: <github-user>/<repo>"
  type        = string
  default     = "diagrig/url-shortener"
}

variable "image_tag" {
  description = "Image tag to run. latest = newest build pushed by the pipeline; or a 7-char commit id."
  type        = string
  default     = "latest"
}

variable "app_service_sku" {
  description = "App Service plan size. B1 = cheapest plan that supports custom containers + Always On."
  type        = string
  default     = "B1"
}

variable "postgres_sku" {
  description = "PostgreSQL Flexible Server size (burstable = cheapest)."
  type        = string
  default     = "B_Standard_B1ms"
}
