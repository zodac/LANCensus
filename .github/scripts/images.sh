# shellcheck shell=bash
# The Docker images that the project's scripts use, besides those in the Dockerfiles. Go must be the version of the Dockerfile:
# .github/scripts/update_dependency_versions.sh moves both together.

# shellcheck disable=SC2034  # used by the scripts that read this file
GO_IMAGE="golang:1.27.5-trixie"
# shellcheck disable=SC2034
POSTGRES_IMAGE="postgres:19.0-alpine"
