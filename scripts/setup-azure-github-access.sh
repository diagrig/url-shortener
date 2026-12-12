#!/usr/bin/env bash
# ONE-TIME bootstrap (allowed by the assignment: "unavoidable bootstrap credentials").
# Run AFTER `terraform apply` (so the resource group exists).
#
# Creates an Azure identity for GitHub Actions that:
#   - logs in WITHOUT a stored password (OIDC federation), only from this repo's main branch
#   - may only manage VMs inside the app's resource group (least privilege)
#
# Usage:  ./scripts/setup-azure-github-access.sh <github-owner>/<repo> [resource-group]
# Needs:  az login, and permission to create app registrations in your Entra tenant.
set -euo pipefail

REPO="${1:?usage: $0 <github-owner>/<repo> [resource-group]}"
RG="${2:-shortener-rg}"

SUB_ID="$(az account show --query id -o tsv)"
TENANT_ID="$(az account show --query tenantId -o tsv)"
RG_ID="$(az group show -n "$RG" --query id -o tsv)"

APP_ID="$(az ad app create --display-name "gha-${REPO//\//-}" --query appId -o tsv)"
az ad sp create --id "$APP_ID" >/dev/null

# "Trust tokens that GitHub issues for pushes to main of this repository."
az ad app federated-credential create --id "$APP_ID" --parameters "{
  \"name\": \"github-main\",
  \"issuer\": \"https://token.actions.githubusercontent.com\",
  \"subject\": \"repo:${REPO}:ref:refs/heads/main\",
  \"audiences\": [\"api://AzureADTokenExchange\"]
}" >/dev/null

sleep 20   # let the new identity propagate in Entra ID before assigning a role

# Least privilege: can run commands on VMs, only inside this resource group.
az role assignment create --assignee "$APP_ID" --role "Virtual Machine Contributor" --scope "$RG_ID" >/dev/null

cat <<EOF

Done. In GitHub: Settings > Secrets and variables > Actions

  Secrets:
    AZURE_CLIENT_ID        = $APP_ID
    AZURE_TENANT_ID        = $TENANT_ID
    AZURE_SUBSCRIPTION_ID  = $SUB_ID

  Variables (not secret):
    AZURE_RESOURCE_GROUP   = $RG
    AZURE_VM_NAME          = (terraform output -raw vm_name)
    APP_URL                = (terraform output -raw app_url)
EOF
