# syntax=docker/dockerfile:1.29
# LANCensus's layer of the sandbox image: the toolchains it needs on top of the shared base (Debian 13,
# nested Docker, Node, git, gh, jq, python3, iproute2, tzdata - see ai-sandbox/image/base/Dockerfile, whose
# pins belong to that repo). Claude Code and the sandbox scripts are added ABOVE this layer, so a Claude
# release never rebuilds anything here. Built by ai-sandbox/sandbox.sh with this directory as the build
# context.
#
# Adds Go and golangci-lint.
# The frontend needs only the base's Node. `ai-sandbox/sandbox.sh update-versions` bumps the FROM tags, so
# keep their shape. .github/scripts/update_dependency_versions.sh bumps those too, and the syntax line.
# A Debian package needs a pinned version, between `# BEGIN DEBIAN PACKAGES` and `# END DEBIAN PACKAGES`.

# The base image to build on - always passed by sandbox.sh.
ARG BASE_IMAGE=ai-sandbox-base:unset

# ── Toolchain source stages (their payload is copied into the shared base) ────
# The newest Go, not go.mod's minimum: the app's own Dockerfile builds with `golang:alpine`.
FROM golang:1.27.5-trixie AS go
FROM golangci/golangci-lint:v2.16.0 AS golangci-lint

# ── Runtime: the shared base + this project's toolchains ──────────────────────
FROM ${BASE_IMAGE}

COPY --from=go            /usr/local/go          /usr/local/go
COPY --from=golangci-lint /usr/bin/golangci-lint /usr/local/bin/golangci-lint

# /home/dev/go is GOPATH, persisted via the `go` cache volume.
ENV PATH=/usr/local/go/bin:/home/dev/go/bin:${PATH}
