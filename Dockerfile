# --- Image recipe for the Go URL shortener (multi-stage build) ---------------
# An IMAGE is a read-only package; a CONTAINER is a running instance of it.
# Multi-stage: stage 1 has the full Go toolchain to COMPILE; stage 2 is a tiny
# image containing only the compiled program. Result: small, fast, few attack surfaces.

# ---- Stage 1: build ---------------------------------------------------------
FROM golang:1.24-alpine AS build
WORKDIR /src
# -mod=mod lets Go fetch any missing dependency checksum; CGO off = fully static binary.
ENV CGO_ENABLED=0 GOFLAGS=-mod=mod

# Dependencies change rarely, so download them BEFORE copying our code: Docker caches
# this layer and code edits don't re-download everything.
COPY go.mod go.sum* ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download || true

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# ---- Stage 2: runtime -------------------------------------------------------
# "distroless static": no shell, no package manager, runs as a non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server

# The Git commit SHA is baked in at build time and shown by /health and the page
# footer, so we can prove WHICH version is running after a deployment.
ARG APP_VERSION=dev
ENV APP_VERSION=${APP_VERSION} LISTEN_ADDR=:8080

USER nonroot:nonroot
EXPOSE 8080
# No curl in this image, so the program probes its own /health endpoint.
HEALTHCHECK --interval=15s --timeout=5s --start-period=20s CMD ["/server", "-healthcheck"]
ENTRYPOINT ["/server"]
