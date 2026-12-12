# URL Shortener (Go) — Cloud-Native Deployment on Azure

A small web service that shortens URLs and redirects visitors, written in **Go with the Gin framework**,
fronted by **Nginx**, storing links in **PostgreSQL** on a **persistent volume**. The project demonstrates
**Provision → Deploy → Automate**:

| Phase | What happens | Tool |
|---|---|---|
| Provision | Azure VM, network, firewall, public IP, bootstrap | Terraform (IaC) |
| Deploy | Nginx + Go app + PostgreSQL containers, persistent DB volume | Docker Compose |
| Automate | Push to `main` → Test → Build → Push to GHCR → Deploy → Verify | GitHub Actions |

**Never done this before? Follow [docs/START_HERE.md](docs/START_HERE.md) step by step.**
New to the concepts? Read [docs/LEARNING_GUIDE.md](docs/LEARNING_GUIDE.md) (explanations, demo script, Q&A prep).

## 1. Application overview

* `GET /` – page with a form and the list of recent links
* `POST /shorten` – form submit; creates a short code (then redirects back with 303)
* `GET /<code>` – HTTP 302 redirect to the original URL, click counter +1 (one atomic SQL statement)
* `GET /health` – checks the database, returns `{"status":"ok","version":"<git sha>"}`
* `GET/POST /api/links` – JSON API (handy with `curl`)
* Table `links(code, url, clicks, created_at)` in PostgreSQL

Components, from the visitor inwards:

| Component | Role |
|---|---|
| **Nginx** | Public front door (reverse proxy). Only published port (80). Forwards to the app, adds proxy headers, rate-limits clients (10 req/s per IP). |
| **Go app (Gin)** | The web service. One static binary in a tiny distroless image, runs as non-root. Reachable only from Nginx. |
| **PostgreSQL 16** | Stores the links. Not published to the host or the internet. |
| **Docker volume `pgdata`** | Persistent storage for the database files; survives restarts and redeployments. |

Configuration comes from environment variables (`DATABASE_URL`, `APP_VERSION`, `LISTEN_ADDR`).
Code layout: `internal/shortener` (pure logic), `internal/store` (PostgreSQL and in-memory storage behind an interface),
`internal/server` (Gin HTTP handlers + page template), `cmd/server` (startup, graceful shutdown).

## 2. Architecture

```mermaid
flowchart LR
  dev([Developer]) -- git push main --> repo[GitHub repository]
  tf([Terraform<br/>run once by you]) -- creates --> azure
  user([Internet user]) -- HTTP :80 --> nsg

  subgraph gha [GitHub Actions on every push to main]
    t[1 Test<br/>go vet + go test<br/>temp Postgres] --> b[2 Build image<br/>push to ghcr.io] --> d[3 Deploy<br/>az vm run-command] --> v[4 Verify<br/>GET /health = new version]
  end
  repo --> t
  b -- image --> reg[(ghcr.io registry)]
  d -- OIDC login, no password --> azure

  subgraph azure [Azure resource group]
    nsg[Network Security Group<br/>only port 80 open]
    subgraph vm [Ubuntu VM + static public IP]
      ng[Nginx container<br/>:80] --> web[Go + Gin container<br/>:8080]
      web -- private Docker network --> db[(PostgreSQL container)]
      db --- vol[(Docker volume<br/>pgdata)]
    end
    nsg --> ng
  end
  vm -- pulls image --> reg
```

```
User -> Nginx -> Go (Gin) -> PostgreSQL -> Persistent Volume
Terraform -> Azure infrastructure
GitHub Actions -> GHCR -> Azure VM deployment
```

## 3. Why a VM + Docker Compose (and not PaaS / Kubernetes)

* **Learning goal:** a VM makes every layer visible (network, OS, containers, volume).
* **Cost/quotas:** one small VM is the cheapest option and avoids managed-database costs and student-subscription quota problems.
* **Right-sized:** a proxy, one app and one database do not need Kubernetes (not required by the assignment).
* **Why Nginx in front of the app:** it is the single public entry point, so the app stays private; it can rate-limit, buffer slow clients and later terminate HTTPS without touching the app code.
* **Trade-off:** we manage the OS, Docker, backups and patching ourselves. PaaS would delegate that to Azure at higher cost.

| Managed by Azure | Managed by us |
|---|---|
| Physical hardware, hypervisor, virtual network fabric, public IP, disk storage | OS updates, Docker, container config, database (incl. backups), app code, firewall rules (as code) |

**Database approach:** PostgreSQL in a container with a named Docker volume (`pgdata`) on the VM disk. The database and the app publish no ports and the firewall only opens port 80, so only Nginx is reachable from the internet.

## 4. Prerequisites (one-time)

1. Azure subscription, [Azure CLI](https://learn.microsoft.com/cli/azure/install-azure-cli), [Terraform ≥ 1.5](https://developer.hashicorp.com/terraform/install) and Docker Desktop installed; `az login`. (Go itself is optional locally: tests also run in the pipeline, and `go.sum` can be generated with Docker.)
2. A GitHub account and this repository pushed to GitHub (lowercase name).
3. An SSH key pair (Azure requires a public key to create the VM; port 22 stays closed): `ssh-keygen -t ed25519`
4. Permission to create an app registration in your Azure tenant (used once in step 5.2).
5. **Dependency lock file:** once, generate `go.sum` and commit it (reproducible builds):
   `docker run --rm -v "${PWD}:/src" -w /src golang:1.24 go mod tidy` (PowerShell) — or `go mod tidy` if Go is installed.

## 5. Provision and configure

### 5.1 Provision infrastructure — the one IaC command

```bash
cd terraform
cp terraform.tfvars.example terraform.tfvars     # edit: subscription_id, image_repository
terraform init
terraform apply        # <-- the single documented IaC command (type "yes" to confirm)
```

`image_repository` must be `ghcr.io/<github-user>/<repo-name>` in lowercase.
Save the apply output and a portal screenshot as evidence in `docs/evidence/`.

### 5.2 Let GitHub Actions deploy (one-time bootstrap, no secrets in Git)

```bash
./scripts/setup-azure-github-access.sh <github-user>/<repo-name>        # Linux/macOS/WSL
.\scripts\setup-azure-github-access.ps1 -Repo "<github-user>/<repo-name>"  # Windows PowerShell
```

It prints three **secrets** and three **variables** to enter in *GitHub → Settings → Secrets and variables → Actions*:
`AZURE_CLIENT_ID`, `AZURE_TENANT_ID`, `AZURE_SUBSCRIPTION_ID` (secrets) and
`AZURE_RESOURCE_GROUP`, `AZURE_VM_NAME`, `APP_URL` (variables; values from `terraform output`).
No password is stored: GitHub proves its identity to Azure with a short-lived OIDC token, and the identity may only manage VMs in this one resource group.

### 5.3 First pipeline run

`git push` to `main`. The first run builds and pushes the image to ghcr.io. The VM must be able to pull it:
after the first *build* job finishes, make the package public (*GitHub → your profile → Packages → this image → Package settings → Change visibility → Public*; the image contains no secrets), then **re-run** the failed deploy job. Needed only once.

## 6. The CI/CD pipeline (`.github/workflows/ci-cd.yml`)

Push or merge to `main` → **Test** (`gofmt` check, `go vet`, `go test` including integration tests against a real temporary PostgreSQL) → **Build** (multi-stage Docker image tagged with the commit SHA, pushed to ghcr.io) → **Deploy** (`az vm run-command` runs `deploy.sh` on the VM: pull image, restart the app container, roll back if unhealthy) → **Verify** (public `/health`, through Nginx, must report the new commit SHA). Pull requests run only the tests. Logs are in the GitHub *Actions* tab. No manual deployment step exists.

## 7. Verify the running application

```bash
APP=$(cd terraform && terraform output -raw app_url)
curl $APP/health                                            # {"status":"ok","version":"<sha>"}
curl -X POST $APP/api/links -H 'Content-Type: application/json' -d '{"url":"https://example.com/long/path"}'
curl -i $APP/<code>                                         # 302 + Location header
```
In a browser: open `$APP`, shorten a URL, refresh → still listed (read from PostgreSQL). Push a commit that changes the banner text in `internal/server/templates/index.html`: the open page shows a "new version deployed" notice, and after reload the banner, the Version (commit SHA) and Container ID in the deployment panel have changed while old links remain. Details: [docs/LIVE_CHANGES.md](docs/LIVE_CHANGES.md).

## 8. Cost (approximate — check the Azure pricing calculator for your region)

| Resource | Roughly |
|---|---|
| VM Standard_B1s | ~US$8–9 / month |
| Standard static public IP | ~US$3–4 / month |
| 30 GB Standard HDD disk | ~US$1–2 / month |
| **Total** | **~US$0.40 per day** running; GitHub Actions and ghcr.io are free for this usage |

**Save money:** `az vm deallocate -g shortener-rg -n shortener-vm`. **Remove everything:** `cd terraform && terraform destroy` (deletes the VM **and the database data**).

## 9. Repository layout

```
cmd/server/                Go entry point (startup, graceful shutdown, -healthcheck flag)
internal/shortener/        short-code generation and URL validation (+ unit tests)
internal/store/            Store interface, PostgreSQL implementation, in-memory fake (+ tests)
internal/server/           Gin routes/handlers, embedded page template (+ HTTP tests)
go.mod                     Go module and dependencies (Gin, pgx)
Dockerfile                 multi-stage image recipe (build with Go, run on distroless)
docker-compose.yml         local development stack (Nginx + app + db)
deploy/docker-compose.prod.yml   production stack on the VM
deploy/nginx/default.conf  Nginx reverse-proxy configuration
deploy/deploy.sh           runs on the VM: pull, restart, health check, rollback
terraform/                 IaC: resource group, network, NSG, public IP, VM, cloud-init
scripts/                   one-time OIDC identity bootstrap (.sh and .ps1)
.github/workflows/ci-cd.yml    the pipeline
docs/LEARNING_GUIDE.md     concepts, demo script, Q&A
docs/LIVE_CHANGES.md       seeing every code change in the browser (local + deployed)
docs/evidence/             provisioning logs / screenshots
```

Run locally with live reload: `docker compose up --build --watch` → http://localhost:8000 (Nginx); every saved change rebuilds the app and reloads the page. Run the tests with `go test ./...`
(the PostgreSQL integration tests are skipped unless `DATABASE_URL` is set).

## 10. Source and AI use

The application and infrastructure code were written with the help of an AI assistant and reviewed and understood by the author.
