##################
# TOOLS (DEBIAN) #
##################

# Use golang (debian) as the base image
FROM golang:1.27.4-trixie AS tools

# Install node.js
COPY --from=node:26.14.0-trixie-slim /usr/local /usr/local

# Install golangci-lint
COPY --from=golangci/golangci-lint:v2.15.0 /usr/bin/golangci-lint /usr/local/bin/golangci-lint

# Install sqlc
COPY --from=sqlc/sqlc:1.31.1 /workspace/sqlc /usr/local/bin/sqlc

# Install goose
COPY --from=ghcr.io/pressly/goose:v3.30.2 /usr/local/bin/goose /usr/local/bin/goose

# Install vdl
COPY --from=varavel/vdl:0.5.0 /usr/local/bin/vdl /usr/local/bin/vdl

# Install task - Change to the official image when it's released
# https://github.com/go-task/task/issues/1801
COPY --from=ghcr.io/varavelio/container-tools/task:3.55.0 /usr/local/bin/task /usr/local/bin/task

# Build time variables
ARG TARGETPLATFORM=unknown \
    DEBIAN_FRONTEND=noninteractive

# Environment variables
ENV \
    CGO_ENABLED=0 \
    PIP_BREAK_SYSTEM_PACKAGES=1 \
    TZ=Etc/UTC

# Install system dependencies and prepare system
RUN set -e && \
    # Add PostgreSQL APT repository
    # https://www.postgresql.org/download/linux/debian/
    apt-get update -qq && apt-get install -yqq --no-install-recommends postgresql-common ca-certificates && \
    /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y && \
    # Install APT packages
    apt-get update -qq && apt-get install -yqq --no-install-recommends \
    tzdata wget unzip curl \
    git zip p7zip-full tree ripgrep jq yq \
    dnsutils iputils-ping iproute2 netcat-openbsd procps \
    python3 python3-pip \
    # Install PostgreSQL clients
    postgresql-client-13 postgresql-client-14 \
    postgresql-client-15 postgresql-client-16 \
    postgresql-client-17 postgresql-client-18 \
    postgresql-client-19 && \
    rm -rf /var/lib/apt/lists/* && \
    # Git config
    git config --global --add safe.directory '*' && \
    # Create backups directory
    mkdir /backups && \
    chmod 777 /backups

WORKDIR /workspaces/pgbackweb

################
# DEVCONTAINER #
################

FROM tools AS devcontainer

CMD ["sleep", "infinity"]

###########
# BUILDER #
###########

FROM tools AS builder

# Copy and install node dependencies
COPY package.json package-lock.json ./
RUN npm ci

# Copy and install go dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy the rest of the files and build
COPY . .
RUN task build

#######################
# PRODUCTION (DEBIAN) #
#######################

FROM debian:trixie-slim AS production

# Build time variables
ARG DEBIAN_FRONTEND=noninteractive

# Environment variables
ENV TZ=Etc/UTC

# Install system dependencies and prepare system
RUN set -e && \
    # Add PostgreSQL APT repository
    # https://www.postgresql.org/download/linux/debian/
    apt-get update -qq && apt-get install -yqq --no-install-recommends postgresql-common ca-certificates && \
    /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y && \
    # Install APT packages
    apt-get update -qq && apt-get install -yqq --no-install-recommends \
    wget unzip tzdata curl iputils-ping \
    # Install PostgreSQL clients
    postgresql-client-13 postgresql-client-14 \
    postgresql-client-15 postgresql-client-16 \
    postgresql-client-17 postgresql-client-18 \
    postgresql-client-19 && \
    rm -rf /var/lib/apt/lists/* && \
    # Create group and user
    groupadd -g 65532 nonroot && \
    useradd -u 65532 -g nonroot -m -s /bin/sh nonroot && \
    # Create backups directory
    mkdir -p /backups && \
    chown -R nonroot:nonroot /backups

WORKDIR /home/nonroot

COPY --from=builder --chown=nonroot:nonroot /workspaces/pgbackweb/dist/app /usr/local/bin/pgbackweb
COPY --from=builder --chown=nonroot:nonroot /workspaces/pgbackweb/dist/change-password /usr/local/bin/change-password

# Migrations run on every container start (see entrypoint script).
COPY --from=tools /usr/local/bin/goose /usr/local/bin/goose
COPY internal/database/migrations /usr/local/share/pgbackweb/migrations
COPY --chmod=755 scripts/docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh

USER nonroot

EXPOSE 8085

ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
