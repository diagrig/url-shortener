#!/usr/bin/env bash
# Runs ON THE VM. Called by the pipeline (via `az vm run-command`) as:
#     /opt/app/deploy.sh <image-tag>
# Pulls the new image, restarts only the app container, and rolls back if the
# new version does not become healthy.
set -euo pipefail
cd /opt/app

NEW_TAG="${1:?usage: deploy.sh <image-tag>}"
OLD_TAG="$(grep '^IMAGE_TAG=' .env | cut -d= -f2 || true)"

set_tag() {
  grep -v '^IMAGE_TAG=' .env > .env.tmp || true
  echo "IMAGE_TAG=$1" >> .env.tmp
  chmod 600 .env.tmp && mv .env.tmp .env
}

wait_healthy() {
  for _ in $(seq 1 30); do
    if curl -fsS http://localhost/health >/dev/null 2>&1; then return 0; fi
    sleep 2
  done
  return 1
}

echo "Deploying tag $NEW_TAG (previous: ${OLD_TAG:-none})"
set_tag "$NEW_TAG"
docker compose pull app
docker compose up -d          # recreates only containers whose config/image changed; db volume untouched

if wait_healthy; then
  echo "Deployment OK: $(curl -fsS http://localhost/health)"
  docker image prune -f >/dev/null
else
  echo "New version unhealthy - rolling back to ${OLD_TAG:-none}" >&2
  if [ -n "${OLD_TAG:-}" ]; then
    set_tag "$OLD_TAG"
    docker compose up -d
  fi
  exit 1
fi
