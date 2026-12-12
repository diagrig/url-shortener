# START HERE: from zero to a deployed, live-updating URL shortener (Windows PowerShell)

**What you will have at the end**

- A web page (Go + Gin behind Nginx, PostgreSQL on a persistent volume) running on an Azure VM.
- Terraform creates the Azure infrastructure with one command; GitHub Actions deploys every push to `main`.
- A page that **visibly changes** whenever you change code: a banner you can edit, a deployment panel (Version = Git commit, Container ID, uptime) and a "new version deployed" notice.

**How changes become visible**

| Where | You do | You see |
|---|---|---|
| On your PC | save a file while `docker compose up --build --watch` runs | the browser tab reloads by itself in ~10-30 s |
| On Azure | `git push` to `main` | yellow "new version deployed" notice in ~3-5 min; after reload the banner, Version and Container ID are new |

Run every command in PowerShell, one block at a time, from the project folder unless stated otherwise.

---

## Step 1. Install the tools (once, ~20 min)

```powershell
winget install --id Git.Git -e
winget install --id Docker.DockerDesktop -e
winget install --id Microsoft.AzureCLI -e
winget install --id Hashicorp.Terraform -e
winget install --id GitHub.cli -e
winget install --id Microsoft.VisualStudioCode -e
```

Close PowerShell, open a **new** one, then **start Docker Desktop** and wait until it says "Engine running" (reboot if it asks). Check everything:

```powershell
git --version; docker --version; docker compose version; az --version | Select-Object -First 1; terraform --version | Select-Object -First 1; gh --version | Select-Object -First 1
```

Why each tool: Git = version history; Docker = builds/runs images and containers; Azure CLI = talk to Azure; Terraform = Infrastructure as Code; GitHub CLI = create the repo and set pipeline settings from the terminal. You do **not** need to install Go: Docker runs it for you.

## Step 2. Unpack the project

```powershell
cd $HOME
Expand-Archive -Path "$HOME\Downloads\shortener-project-go.zip" -DestinationPath "$HOME" -Force
cd "$HOME\shortener-project"
code .
```

(Adjust the zip path if you saved it elsewhere.) `code .` opens the folder in VS Code; you will edit files there.

## Step 3. Generate the dependency lock file `go.sum` (once)

```powershell
docker run --rm -v "${PWD}:/src" -w /src golang:1.24 sh -c "gofmt -w . && go mod tidy"
```

This downloads Gin and the PostgreSQL driver and writes `go.sum` (exact checksums, so builds are reproducible). It also normalises formatting. It will be committed in Step 6.

## Step 4. Run it on your PC and watch a change appear

```powershell
docker compose up --build --watch
```

Open **http://localhost:8000**. You see a blue banner "URL Shortener - release 1", the deployment panel (Version `local-dev`) and the form. Shorten a URL and click the short link (the click counter goes up).

Now the important part, **leave that window running** and edit `internal/server/templates/index.html` in VS Code. Change the line under `DEMO LINE`:

```html
<div class="banner">URL Shortener - release 2 (my change)</div>
```

Save. Compose rebuilds the app container; within ~10-30 s your open browser tab **reloads by itself** with the new banner, and the **Container** ID in the panel is different. The same works for any `.go` file. Your links stay, because the database lives in a separate container and volume.

Stop with `Ctrl+C`. Useful afterwards:

```powershell
docker compose down        # remove containers, KEEP data
docker compose down -v     # remove containers AND the database volume
```

Run the automated checks (the same ones the pipeline runs):

```powershell
docker run --rm -v "${PWD}:/src" -w /src golang:1.24 gofmt -l .      # must print nothing
docker run --rm -v "${PWD}:/src" -w /src golang:1.24 go vet ./...
docker run --rm -v "${PWD}:/src" -w /src golang:1.24 go test ./...
```

## Step 5. Put the code on GitHub

Pick a **lowercase** repository name, e.g. `url-shortener`, and note your GitHub user name.

```powershell
git config --global user.name "Your Name"
git config --global user.email "you@example.com"
gh auth login                      # choose GitHub.com, HTTPS, login with browser
git init -b main
gh repo create url-shortener --public --source . --remote origin
```

Do **not** push yet (the pipeline needs Azure settings first). Check that no secret would be committed: `git status` must not list `terraform.tfvars` or `.tfstate` files (they are git-ignored).

## Step 6. Create the Azure infrastructure with Terraform (IaC)

```powershell
az login
az account show --query id -o tsv          # this is your subscription id
if (-not (Test-Path "$HOME\.ssh\id_ed25519.pub")) { ssh-keygen -t ed25519 }   # press Enter at every question
```

Create the settings file (replace the two values: your subscription id, your GitHub user and repo name, all lowercase):

```powershell
Copy-Item terraform\terraform.tfvars.example terraform\terraform.tfvars
notepad terraform\terraform.tfvars
```

```
subscription_id  = "YOUR-SUBSCRIPTION-ID"
image_repository = "ghcr.io/your-github-user/url-shortener"
```

Then the one IaC command (type `yes` when asked; takes ~3-5 min):

```powershell
terraform -chdir=terraform init
terraform -chdir=terraform apply
```

Save evidence for the assignment (keep the output, and take a screenshot of the resources in the Azure portal into `docs/evidence`):

```powershell
terraform -chdir=terraform output | Out-File -Encoding utf8 docs\evidence\terraform-output.txt
terraform -chdir=terraform state list | Out-File -Encoding utf8 docs\evidence\terraform-resources.txt
```

What was created: resource group, virtual network, firewall (only port 80 open), static public IP, an Ubuntu VM that installs Docker on first boot and starts the database (with a generated password that is never in Git).

## Step 7. Let GitHub Actions deploy to Azure (no passwords stored)

```powershell
.\scripts\setup-azure-github-access.ps1 -Repo "your-github-user/url-shortener"
```

It prints the values below. Set them in GitHub (copy the three ids from the script output):

```powershell
gh secret set AZURE_CLIENT_ID --body "PASTE-APP-ID"
gh secret set AZURE_TENANT_ID --body "PASTE-TENANT-ID"
gh secret set AZURE_SUBSCRIPTION_ID --body "PASTE-SUBSCRIPTION-ID"
gh variable set AZURE_RESOURCE_GROUP --body "shortener-rg"
gh variable set AZURE_VM_NAME --body (terraform -chdir=terraform output -raw vm_name)
gh variable set APP_URL --body (terraform -chdir=terraform output -raw app_url)
```

If the script fails with "insufficient privileges" your Azure account may not be allowed to create app registrations: ask the course staff or use your university tenant.

## Step 8. First deployment

```powershell
git add -A
git commit -m "Initial URL shortener"
git push -u origin main
gh run watch
```

The **test** and **build** jobs should pass. The **deploy** job fails the first time, because the new image on ghcr.io is private and the VM cannot pull it. Fix it once:

1. GitHub, your profile, **Packages**, `url-shortener`, **Package settings**, **Change visibility**, **Public**.
2. Re-run:

```powershell
gh run rerun --failed
gh run watch
```

When all four jobs (test, build, deploy, verify) are green:

```powershell
$APP = terraform -chdir=terraform output -raw app_url
curl.exe $APP/health
```

Open `$APP` in the browser. Same page as locally, but now the panel shows the **Git commit** as Version and the VM's container ID.

## Step 9. See a code change go live (this is your demo)

Keep the live site open in one tab. Change the banner again in `internal/server/templates/index.html` (e.g. `release 3`), then:

```powershell
git add -A
git commit -m "Banner: release 3"
git push
gh run watch
```

After about 3-5 minutes (when the new container is running) the open tab shows the yellow **new version deployed** notice. Click **Reload now**: new banner, new Version (compare with the commit id in the Actions run), new Container ID, and your old links are still there (persistent volume).

## Step 10. Evidence checklist (put in `docs/evidence`)

- Terraform apply output / `terraform output` files and a portal screenshot (Step 6).
- A screenshot of the green pipeline run (Step 8/9).
- A screenshot of the live page showing the changed banner and the Version.
- Fill the README sections that mention your names/URLs if any remain (platform choice, costs and diagram are already written).

## Step 11. Cost control and clean-up

```powershell
az vm deallocate -g shortener-rg -n (terraform -chdir=terraform output -raw vm_name)   # pause (stops compute billing)
terraform -chdir=terraform destroy                                                      # delete everything AND the data
```

Do the demo, collect the evidence, then destroy or deallocate.

## Troubleshooting

| Symptom | Fix |
|---|---|
| `docker` not found / engine not running | start Docker Desktop, wait for "Engine running" |
| `--watch` unknown | update Docker Desktop (Compose 2.22+) |
| Port 8000 in use | change `"8000:80"` in `docker-compose.yml` |
| Page does not reload locally | check the PowerShell window is still running `docker compose up --watch` and that you saved the file; refresh once |
| Pipeline `test` fails on gofmt | run the Step 3 command again and commit |
| Deploy cannot pull image | make the package public (Step 8) |
| Deploy: `AuthorizationFailed` | role assignment still propagating: wait 2 min and re-run |
| Site not reachable right after `apply` | VM is still installing Docker: wait ~3 min |
| `terraform apply`: quota/region error | set `location = "northeurope"` (or another region) in `terraform.tfvars` |

More background: `docs/LEARNING_GUIDE.md` (concepts, demo script, Q&A), `docs/LIVE_CHANGES.md`.
