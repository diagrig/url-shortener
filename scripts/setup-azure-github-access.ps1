# ONE-TIME bootstrap (PowerShell version). Run AFTER `terraform apply`.
# Creates an Azure identity for GitHub Actions that logs in WITHOUT a stored password
# (OIDC federation, only from this repo's main branch) and may only manage VMs inside
# the app's resource group (least privilege).
#
# Usage:  .\scripts\setup-azure-github-access.ps1 -Repo "github-user/repo-name"
# Needs:  az login, and permission to create app registrations in your Entra tenant.
param(
    [Parameter(Mandatory = $true)][string]$Repo,
    [string]$ResourceGroup = "shortener-rg"
)
$ErrorActionPreference = "Stop"

$subId    = az account show --query id -o tsv
$tenantId = az account show --query tenantId -o tsv
$rgId     = az group show -n $ResourceGroup --query id -o tsv

$appId = az ad app create --display-name ("gha-" + $Repo.Replace("/", "-")) --query appId -o tsv
az ad sp create --id $appId | Out-Null
$spObjectId = az ad sp show --id $appId --query id -o tsv

# "Trust tokens that GitHub issues for pushes to main of this repository."
# The JSON goes through a temp file because PowerShell mangles quotes passed to az.
$credential = @{
    name      = "github-main"
    issuer    = "https://token.actions.githubusercontent.com"
    subject   = "repo:${Repo}:ref:refs/heads/main"
    audiences = @("api://AzureADTokenExchange")
} | ConvertTo-Json -Compress
$tmp = Join-Path $env:TEMP "federated-credential.json"
[System.IO.File]::WriteAllText($tmp, $credential, (New-Object System.Text.UTF8Encoding($false)))
az ad app federated-credential create --id $appId --parameters "@$tmp" | Out-Null
Remove-Item $tmp

Start-Sleep -Seconds 20   # let the new identity propagate in Entra ID before assigning a role

# Least privilege: can run commands on VMs, only inside this resource group.
az role assignment create --assignee-object-id $spObjectId --assignee-principal-type ServicePrincipal `
    --role "Virtual Machine Contributor" --scope $rgId | Out-Null

Write-Host ""
Write-Host "Done. In GitHub: Settings > Secrets and variables > Actions"
Write-Host ""
Write-Host "  Secrets:"
Write-Host "    AZURE_CLIENT_ID        = $appId"
Write-Host "    AZURE_TENANT_ID        = $tenantId"
Write-Host "    AZURE_SUBSCRIPTION_ID  = $subId"
Write-Host ""
Write-Host "  Variables (not secret):"
Write-Host "    AZURE_RESOURCE_GROUP   = $ResourceGroup"
Write-Host "    AZURE_VM_NAME          = (terraform -chdir=terraform output -raw vm_name)"
Write-Host "    APP_URL                = (terraform -chdir=terraform output -raw app_url)"
