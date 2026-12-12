# Learning Guide — what every piece is and why it exists

Read this before the demo. If you can explain section 2 and 4 in your own words, you meet the "understanding" requirement (25% + the pass/fail gate).

## 1. The big picture in one paragraph

We have a small web service written in **Go (Gin)**, a **Nginx** front door and a database. **Terraform** (Infrastructure as Code) creates a virtual computer in Azure with a firewall and a public IP. On that computer **Docker** runs Nginx, the app and the database as containers; only Nginx is visible from the internet. **GitHub Actions** (CI/CD) watches the `main` branch: when code changes, it tests it, packs it into a new **image**, and tells the VM to run that new image. The database data lives in a **volume**, so replacing the app never deletes the data.

```
You edit code -> git push main -> [Test -> Build image -> Deploy -> Verify] -> new version live
Terraform (once) -> creates VM + network + firewall that the pipeline deploys INTO
```

## 2. Vocabulary (the things you said you don't yet understand)

| Term | Plain meaning | In this project |
|---|---|---|
| **Image** | A frozen, read-only package: OS libs + our compiled Go program. Like an installer. | Built from `Dockerfile`, stored in ghcr.io, tagged with the commit SHA |
| **Container** | A running instance of an image, isolated from other processes. Like a running program. | `app` and `db` containers on the VM |
| **Registry** | A server that stores images. | ghcr.io (GitHub Container Registry) |
| **Docker Compose** | A file describing several containers that run together. | `deploy/docker-compose.prod.yml` |
| **Volume** | Storage outside the container's own disk; survives container deletion. | `pgdata` holds PostgreSQL files |
| **Reverse proxy (Nginx)** | A server that receives visitors' requests and forwards them to the real app behind it. | Only public entry point; rate-limits, forwards `Host`/`X-Forwarded-*` headers |
| **Gin** | A popular Go web framework (routing, JSON, templates). | `internal/server/server.go` |
| **Multi-stage build** | A Dockerfile that compiles in one image and copies only the result into a tiny final image. | `Dockerfile` (Go toolchain → distroless) |
| **Interface (Go)** | A list of methods; any type that has them fits. Lets tests swap PostgreSQL for an in-memory fake. | `store.Store` |
| **Pod** | Kubernetes' smallest unit: 1+ containers sharing network/storage. **We don't use Kubernetes**; a Compose "service" is the simpler cousin. |  — |
| **IaC (Infrastructure as Code)** | Describing cloud resources in files, then letting a tool create them. Repeatable, reviewable, in Git. | `terraform/*.tf` |
| **Terraform state** | Terraform's notebook of what it created (includes the DB password → never in Git). | `terraform.tfstate` (git-ignored) |
| **Idempotent** | Running it again gives the same result; it only changes differences. | `terraform apply` twice = nothing changes |
| **Resource group** | A folder of Azure resources; delete it → all gone. | `shortener-rg` |
| **VNet / Subnet** | Your private network in Azure. | `10.10.0.0/16` |
| **NSG** | Azure firewall rules for a VM's network card. | Only port 80 open; port 22 closed |
| **cloud-init** | A script the VM runs on first boot (bootstrap). | Installs Docker, writes config, starts DB |
| **CI** (Continuous Integration) | Automatically build + test every change. | `test` and `build` jobs |
| **CD** (Continuous Delivery/Deployment) | Automatically release the tested change. | `deploy` + `verify` jobs |
| **OIDC federation** | Login without a stored password: GitHub shows Azure a signed, short-lived token; Azure trusts it for this repo only. | `azure/login` step |
| **Secret** | Value that must not be in Git. | DB password (Terraform → VM `.env`), Azure IDs (GitHub secrets) |
| **PaaS vs VM** | PaaS: Azure runs the OS/runtime for you. VM: you do. | We chose VM |

## 3. How the files fit together (read in this order)

1. `internal/shortener/shortener.go` — pure logic: random 7-character codes and URL validation. No web, no database.
2. `internal/store/store.go` — the `Store` interface (Create, Visit, Recent, Ping). `postgres.go` is the real implementation (SQL); `memory.go` is a fake used by tests.
3. `internal/server/server.go` + `templates/index.html` — the Gin routes and the page. **Know where the banner is** (`index.html`, the `DEMO LINE`).
4. `cmd/server/main.go` — starts everything: reads `DATABASE_URL`, connects (retrying until the DB is up), starts the HTTP server, shuts down cleanly on `docker stop`.
5. `Dockerfile` — multi-stage: compile with Go, then copy the single binary into a tiny distroless image that runs as non-root. `APP_VERSION` is baked in so `/health` reveals which commit runs.
6. `deploy/nginx/default.conf` — the reverse proxy: public port 80 → `app:8080`.
7. `docker-compose.yml` — local run (Nginx + app + db + volume). Try it: `docker compose up --build -d`.
8. `terraform/main.tf` — Azure resources, top to bottom: random password → resource group → network → public IP → firewall (NSG) → NIC → VM (+ cloud-init).
9. `terraform/cloud-init.yaml.tftpl` + `deploy/docker-compose.prod.yml` — what the VM does on first boot.
10. `.github/workflows/ci-cd.yml` — the pipeline, job by job (below).
11. `deploy/deploy.sh` — runs on the VM during each deployment.

## 4. How a code change travels (the question you will be asked)

1. You change `index.html` and `git push` to `main`.
2. GitHub starts the workflow automatically (`on: push: branches: [main]`).
3. **test** job: starts a temporary PostgreSQL, checks formatting (`gofmt`), runs `go vet` and `go test` (unit tests plus integration tests against that PostgreSQL). Failure → pipeline stops; nothing is deployed.
4. **build** job: `docker build` → image tagged with the first 7 chars of the commit SHA → pushed to ghcr.io (the Go program is compiled inside the build).
5. **deploy** job: logs in to Azure with OIDC, calls `az vm run-command` which runs `/opt/app/deploy.sh <tag>` on the VM. The script pulls the image, runs `docker compose up -d` (only the app container is replaced; the `db` container and the `pgdata` volume are untouched), waits for `/health`, and rolls back to the previous tag if the new one is unhealthy.
6. **verify** step: the runner calls the *public* `/health`; it must return the new SHA, else the run is red.

## 5. Where secrets are

| Secret | Where it lives | Not in |
|---|---|---|
| DB password | Generated by Terraform → in Terraform state and `/opt/app/.env` (mode 0600) on the VM | Git, image, workflow |
| Azure client/tenant/subscription IDs | GitHub Actions secrets | Git |
| Azure login credential | None stored (OIDC token per run) | anywhere |
| Registry push credential | Automatic `GITHUB_TOKEN`, short-lived | anywhere |

## 6. Live demo script (about 10 minutes)

**Before the session:** infrastructure applied, pipeline green at least once, `docs/evidence/` filled, browser tabs open: app URL, GitHub Actions, Azure portal (resource group), your repo `terraform/main.tf`.

1. **Architecture (1 min):** show the diagram in the README; say who manages what.
2. **App (1.5 min):** open the public URL, add a link, refresh (still there), click the short link (redirect, click count +1). Mention the DB is a container with a volume and is not reachable from the internet (NSG has only port 80; compose publishes no DB port).
3. **IaC (2 min):** open `terraform/main.tf`; name the main resources; show the evidence (apply output) and the resources in the Azure portal. Say: `terraform apply` is the one command; running it again changes nothing.
4. **CI/CD (4 min):** edit the banner text `URL Shortener - release 1` → `URL Shortener - release 2` in `internal/server/templates/index.html` (the line under the `DEMO LINE` comment), commit and push to `main`. Open the Actions tab: show test → build → deploy → verify. While it runs, explain each job. The open page shows the yellow "new version deployed - Reload now" notice by itself; reload: new banner, the deployment panel's Version and Container changed, old links still present (persistence).
   *If the run is slow:* show the running workflow and a previous successful run.
5. **Questions (rest):** see section 7.

## 7. Questions to expect — and short answers

* **Why a VM instead of App Service / Kubernetes?** Smallest, cheapest, makes every layer visible; app is too small to need orchestration. Trade-off: we patch and operate the OS and Docker.
* **What is the difference between an image and a container?** Image = package/recipe result; container = running instance.
* **Why does data survive a redeploy?** DB data is in a named volume on the VM disk; we replace only the app container.
* **What would delete the data?** `terraform destroy`, deleting the VM disk, or `docker compose down -v`.
* **Why is the database not public?** NSG opens only port 80, and compose doesn't publish 5432; only the app container can reach `db` on the Docker network.
* **How do you avoid committing secrets?** Generated at provision time, injected into the VM; `.gitignore` excludes state and tfvars; pipeline uses OIDC.
* **What does the pipeline check?** `gofmt`, `go vet` and `go test` against real PostgreSQL (before deploy) and the public `/health` version check (after deploy).
* **What if the new version is broken?** Tests block it; if it still fails at startup, `deploy.sh` rolls back to the previous image tag.
* **How is it reproducible?** Prerequisites + one `terraform apply` + one setup script + push to `main`.
* **Pod vs container?** (Course concept) A pod is Kubernetes' unit holding one or more tightly-coupled containers sharing network and storage; we run plain containers with Compose.
* **IaC vs CI/CD?** IaC builds the *environment* (rarely); CI/CD ships *application versions* into it (every change).
* **Small change task they may ask for:** change the heading, change `CodeLength` in `internal/shortener/shortener.go`, change the number passed to `h.recent(...)` in `internal/server/server.go`, add a line to `deploy.sh`, open a port in the NSG. Practise each on your own copy.

## 8. Suggested order to work (so you learn as you go)

1. Run locally: `go test ./...` (needs Go) or just `docker compose up --build -d`; add a link; `docker compose down` and `up` again → data is still there; `docker compose down -v` → gone (that's what a volume is).
2. Read `terraform/main.tf` with section 2 open; run `terraform plan` before `apply` and read the output (it lists what will be created).
3. Apply, open the Azure portal, find each resource.
4. Set up GitHub access, push, watch the pipeline, fix the "make image public" one-time step.
5. Rehearse the demo twice, including one deliberate small change.
6. Save evidence: `terraform apply` output, portal screenshot, green Actions run.

## 9. Troubleshooting

| Symptom | Likely cause |
|---|---|
| `terraform apply`: SKU/region not available | change `vm_size` or `location` in `terraform.tfvars` |
| Deploy job: `manifest unknown` / pull denied | ghcr image still private → make it public (README 5.3) |
| `azure/login` fails | secrets wrong, or federated credential subject doesn't match `repo:<owner>/<repo>:ref:refs/heads/main` |
| Verify job times out | on the VM: `az vm run-command invoke ... --scripts "docker compose -f /opt/app/docker-compose.yml logs --tail 50"` |
| VM not ready right after apply | cloud-init takes ~2–3 min to install Docker; wait, then re-run the pipeline |
