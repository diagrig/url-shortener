# Seeing every code change in the browser

The page has a **banner** and a **deployment panel** so any change is visible:

| What you see | Where it comes from | Changes when |
|---|---|---|
| Blue banner text | `internal/server/templates/index.html` (line under `DEMO LINE`) | you edit that text |
| Version (Git commit) | `APP_VERSION` build arg = 7-char commit SHA (`local-dev` locally) | every push to `main` |
| Container | container ID (`os.Hostname()`) | every redeploy/rebuild |
| Started / "x ago" | process start time + `/api/info` uptime | every restart |
| Yellow "new version deployed - Reload now" | page polls `GET /api/info` every 5 s | the running build differs from the page you have open |

`GET /api/info` returns `{"version","hostname","started_at","uptime_seconds"}`; `GET /health` is unchanged (the pipeline relies on it).

## A. Local loop (seconds after you save)

```powershell
docker compose up --build --watch
```

Open http://localhost:8000. Edit and save any `.go` file or `index.html`: Compose rebuilds the app image and restarts only the app container; the open page **reloads itself** within ~5 s of the new container starting (the deployed site shows the yellow notice instead, so you can point at it during the demo). The database and its data are untouched.

Stop with `Ctrl+C`; `docker compose down` removes containers but keeps data (`down -v` also deletes the volume).

## B. Deployed loop (about 3-5 minutes after `git push`)

```powershell
# edit internal/server/templates/index.html, e.g. "release 1" -> "release 2"
git add -A
git commit -m "Banner: release 2"
git push
```

GitHub -> Actions: test -> build -> deploy -> verify. Keep the live site open: when the new container is up, the yellow notice appears; reload and compare Version and Container with the Actions run (Version = the commit SHA shown there).
