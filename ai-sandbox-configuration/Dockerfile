# syntax=docker/dockerfile:1.7
# LANCensus's layer of the sandbox image: the toolchains it needs on top of the shared base (Debian 13,
# nested Docker, Node, git, gh, jq, python3, iproute2, tzdata - see ai-sandbox/image/base/Dockerfile, whose
# pins belong to that repo). Claude Code and the sandbox scripts are added ABOVE this layer, so a Claude
# release never rebuilds anything here. Built by ai-sandbox/sandbox.sh with this directory as the build
# context.
#
# Adds Go, the tools backend/Makefile calls (golangci-lint, golint, swag) and arp-scan, which the app runs.
# The frontend needs only the base's Node. `ai-sandbox/sandbox.sh update-versions` bumps the FROM tags and
# the BEGIN/END DEBIAN PACKAGES block, so keep their shape; the two `go install` pins are bumped by hand.

# The base image to build on - always passed by sandbox.sh.
ARG BASE_IMAGE

# ── Toolchain source stages (their payload is copied into the shared base) ────
# The newest Go, not go.mod's minimum: the app's own Dockerfile builds with `golang:alpine`.
FROM golang:1.27.5-trixie AS go
FROM golangci/golangci-lint:v2.16.0 AS golangci-lint

# swag follows github.com/swaggo/swag in backend/go.mod, so `make swag` generates what the app compiles with.
FROM go AS go-tools
RUN GOBIN=/out go install github.com/swaggo/swag/cmd/swag@v1.16.6 \
    && GOBIN=/out go install golang.org/x/lint/golint@v0.0.0-20241112194109-818c5a804067

# ── Runtime: the shared base + this project's toolchains ──────────────────────
FROM ${BASE_IMAGE}
SHELL ["/bin/bash", "-o", "pipefail", "-c"]

COPY --from=go            /usr/local/go          /usr/local/go
COPY --from=golangci-lint /usr/bin/golangci-lint /usr/local/bin/golangci-lint
COPY --from=go-tools      /out/                  /usr/local/bin/

# /home/dev/go is GOPATH, persisted via the `go` cache volume.
ENV PATH=/usr/local/go/bin:/home/dev/go/bin:${PATH}

# arp-scan:     what the app runs to find hosts.
# libcap2-bin:  setcap, below.
# make:         backend/Makefile and frontend/Makefile.
# shellcheck:   lints the shell scripts in backend/configs.
# hadolint ignore=DL3009
# BEGIN DEBIAN PACKAGES
RUN --mount=type=cache,target=/var/cache/apt,sharing=locked --mount=type=cache,target=/var/lib/apt,sharing=locked \
    apt-get update && apt-get install -yqq --no-install-recommends \
        arp-scan="1.10.0-2+b1" \
        libcap2-bin="1:2.75-10+deb13u1+b3" \
        make="4.4.1-2" \
        shellcheck="0.10.0-1"
# END DEBIAN PACKAGES

# arp-scan needs raw sockets, and `dev` has no sudo: give the binary the one capability it uses.
RUN setcap cap_net_raw+ep /usr/sbin/arp-scan
