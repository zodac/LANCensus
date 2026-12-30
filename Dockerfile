FROM --platform=$BUILDPLATFORM node:26.15.1-alpine AS frontend

WORKDIR /src/frontend

COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund

COPY assets/logo.svg assets/logo.png /src/assets/
COPY frontend/ .
RUN npm run build


FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS builder

RUN apk add --no-cache libcap-setcap

WORKDIR /src

COPY backend/go.mod backend/go.sum ./
RUN go mod download

COPY backend/ .
COPY --from=frontend /src/frontend/dist/ internal/web/ui/
COPY VERSION ./

ARG TARGETOS TARGETARCH
# Empty: the version in the VERSION file
ARG VERSION=""
# The tag leaves out what pgx only needs for query modes that aren't used here: 1.4 MB. The gate tests with the same tag
# The file capability gives a non-root user raw sockets. It works with `no-new-privileges` too
RUN CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
        go build -trimpath -tags nopgxregisterdefaulttypes -ldflags="-s -w -X main.version=${VERSION:-$(cat VERSION)}" -o /lancensus ./cmd/lancensus \
    && setcap cap_net_raw+ep /lancensus


FROM scratch

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY LICENSE THIRD_PARTY_NOTICES.txt /licences/
COPY --from=builder /lancensus /lancensus

USER 10001:10001

ENTRYPOINT ["/lancensus"]

# Up to a minute of waiting for PostgreSQL is normal at startup
HEALTHCHECK --interval=30s --timeout=5s --start-period=75s --start-interval=1s --retries=3 CMD ["/lancensus", "healthcheck"]

# Last, so a new revision or build date never invalidates a layer
ARG BUILD_DATE="1970-01-01T00:00:00Z"
ARG GIT_REVISION="0000000000000000000000000000000000000000"
ARG VERSION="0.0.0"
LABEL org.opencontainers.image.created="${BUILD_DATE}" \
      org.opencontainers.image.description="A small self-hosted device inventory for a home network" \
      org.opencontainers.image.documentation="https://github.com/zodac/LANCensus#readme" \
      org.opencontainers.image.licenses="0BSD AND MIT AND ISC AND BSD-3-Clause AND Apache-2.0 AND MPL-2.0 AND OFL-1.1" \
      org.opencontainers.image.revision="${GIT_REVISION}" \
      org.opencontainers.image.source="https://github.com/zodac/LANCensus" \
      org.opencontainers.image.title="LANCensus" \
      org.opencontainers.image.url="https://github.com/zodac/LANCensus" \
      org.opencontainers.image.version="${VERSION}"
