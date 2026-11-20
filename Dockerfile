# syntax=docker/dockerfile:1@sha256:4edf897a3ffa55b89f906fc8cc78afdb3f1834cc9c7083565e611a8a7d5fe99e

# The web, build and tools stages run on the runner's own platform, so only the
# runtime stage of the arm64 image goes through QEMU.
ARG BUILDPLATFORM

FROM --platform=$BUILDPLATFORM node:24-slim@sha256:dc26ae92c9fb15cf6b1d63e20f0944b2efe0f115b20e00be48fb23fceb061c54 AS web
WORKDIR /src
COPY web/ ./web/
RUN npm --prefix web ci --no-audit --no-fund
RUN npm --prefix web run build

FROM --platform=$BUILDPLATFORM golang:1.27.4-bookworm@sha256:4fa7c968ba93f1635670522dbb01a2c78150443e1385746924566079f36570ea AS build
WORKDIR /src

# Modules first, so the download stays cached across source changes.
COPY go.mod go.sum ./
RUN go mod download

# web/embed.go embeds web/dist, so the built SPA goes there.
COPY cmd ./cmd
COPY internal ./internal
COPY web/*.go ./web/
COPY --from=web /src/web/dist ./web/dist

ARG TARGETOS
ARG TARGETARCH
# Shown in the startup banner; CI passes the release tag.
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -ldflags "-s -w -X github.com/junkerderprovinz/bombvault/internal/api.Version=${VERSION}" -o /out/bombvault ./cmd/bombvault

FROM --platform=$BUILDPLATFORM debian:stable-slim@sha256:fbfb4059d2127120aa05b6e6064523d2102552f0cf0026ddf0701c12f1f8f3e0 AS tools
# Debian's restic is older than 0.17, which --insecure-no-password needs, and
# its rclone 1.60 breaks some backends (Jottacloud fails restic init), so both
# come from upstream. fetch-tool.sh checks them against upstream's signed
# SHA256SUMS, which is why a version bump is all an update takes.
# renovate: datasource=github-releases depName=restic/restic
ARG RESTIC_VERSION=0.19.1
# renovate: datasource=github-releases depName=rclone/rclone
ARG RCLONE_VERSION=1.76.0
ARG TARGETARCH
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl gpg gpgv bzip2 unzip \
    && rm -rf /var/lib/apt/lists/*
COPY scripts/fetch-tool.sh /fetch/
COPY scripts/keys /fetch/keys
RUN sh /fetch/fetch-tool.sh restic "${RESTIC_VERSION}" "${TARGETARCH}" /out \
    && sh /fetch/fetch-tool.sh rclone "${RCLONE_VERSION}" "${TARGETARCH}" /out

FROM debian:stable-slim@sha256:fbfb4059d2127120aa05b6e6064523d2102552f0cf0026ddf0701c12f1f8f3e0 AS runtime

LABEL org.opencontainers.image.title="bombvault" \
      org.opencontainers.image.description="Backup & disaster recovery for Docker containers and KVM/libvirt VMs, powered by restic." \
      org.opencontainers.image.source="https://github.com/junkerderprovinz/bombvault" \
      org.opencontainers.image.licenses="AGPL-3.0-only"

# Dashboards that read container labels list BombVault with these. The address
# depends on the host, so the template sets homepage.href.
LABEL homepage.group="Backup" \
      homepage.name="BombVault" \
      homepage.icon="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/icon.png?v=6" \
      homepage.description="Backup and disaster recovery for containers and VMs" \
      glance.name="BombVault" \
      glance.icon="https://raw.githubusercontent.com/junkerderprovinz/bombvault/main/.github/assets/icon.png?v=6" \
      glance.description="Backup and disaster recovery for containers and VMs"

# curl is for the Backup Everything hooks, which run in this container and use
# it for health pings.
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates libvirt-clients qemu-utils openssh-client tini curl \
    && rm -rf /var/lib/apt/lists/*

COPY --from=tools /out/restic /out/rclone /usr/local/bin/
RUN restic version && rclone version

COPY --from=build /out/bombvault /usr/local/bin/bombvault

ENV DATA_DIR=/config \
    HOST_MOUNT_ROOT=/host/user \
    PORT=3000 \
    HTTPS_PORT=3443

# Hours one backup may hold its domain lock before it is cancelled. Empty means
# 48, 0 means no limit.
ENV BACKUP_MAX_HOURS=

VOLUME /config
EXPOSE 3000 3443

# The binary checks its own /api/health, so the healthcheck needs no shell. A
# backup never keeps the API from starting, so 40s covers the cold start.
HEALTHCHECK --interval=30s --timeout=5s --start-period=40s --retries=3 \
    CMD ["/usr/local/bin/bombvault", "healthcheck"]

# A killed restic leaves its rclone child to PID 1, and virsh does the same with
# ssh. tini reaps them, and -g passes SIGTERM to the whole process group so
# docker stop shuts everything down.
ENTRYPOINT ["/usr/bin/tini", "-g", "--", "/usr/local/bin/bombvault"]
