##################
# TOOLS (DEBIAN) #
##################

# Use golang (debian) as the base image
FROM golang:1.27.5-trixie AS tools

# Install uv and python
COPY --from=ghcr.io/astral-sh/uv:0.13.16 /uv /uvx /bin/
RUN uv python install 3.15 && uv cache clean

# Install node.js
COPY --from=node:26.15.0-trixie-slim /usr/local /usr/local

# Install golangci-lint
COPY --from=golangci/golangci-lint:v2.16.0 /usr/bin/golangci-lint /usr/local/bin/golangci-lint

# Install sqlc
COPY --from=sqlc/sqlc:1.31.1 /workspace/sqlc /usr/local/bin/sqlc

# Install goose
COPY --from=ghcr.io/pressly/goose:v3.30.2 /usr/local/bin/goose /usr/local/bin/goose

# Install vdl
COPY --from=varavel/vdl:0.5.0 /usr/local/bin/vdl /usr/local/bin/vdl

# Install task - Change to the official image when it's released
# https://github.com/go-task/task/issues/1801
COPY --from=ghcr.io/varavelio/container-tools/task:3.55.0 /usr/local/bin/task /usr/local/bin/task

# Install dprint
COPY --from=ghcr.io/varavelio/container-tools/dprint:0.67.1 /usr/local/bin/dprint /usr/local/bin/dprint

# Environment variables
ENV \
    CGO_ENABLED=0 \
    TZ=Etc/UTC \
    LANG=en_US.UTF-8 \
    LC_ALL=en_US.UTF-8

# Build time variables
ARG DEBIAN_FRONTEND=noninteractive

RUN set -e && \
    # Install APT packages
    apt-get update -yqq && \
    apt-get install -yqq --no-install-recommends \
    ca-certificates wget curl git \
    zip unzip p7zip-full tree ripgrep jq yq bash-completion \
    dnsutils iputils-ping iproute2 netcat-openbsd procps && \
    # Install SQLite
    apt-get install -yqq --no-install-recommends sqlite3 && \
    # Install PostgreSQL clients
    # https://www.postgresql.org/download/linux/debian/
    apt-get install -yqq --no-install-recommends postgresql-common && \
    /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y && \
    apt-get update -yqq && \
    apt-get install -yqq --no-install-recommends \
    postgresql-client-13 postgresql-client-14 \
    postgresql-client-15 postgresql-client-16 \
    postgresql-client-17 postgresql-client-18 \
    postgresql-client-19 && \
    # Set the timezone
    apt-get install -yqq --no-install-recommends tzdata && \
    ln -snf /usr/share/zoneinfo/$TZ /etc/localtime && \
    echo $TZ > /etc/timezone && \
    # Generate the locales
    apt-get install -yqq --no-install-recommends locales && \
    sed -i '/en_US.UTF-8/s/^# //g' /etc/locale.gen && locale-gen && \
    # Cleanup APT cache (always do this after all apt-get commands)
    rm -rf /var/lib/apt/lists/* && \
    # Git config
    git config --global --add safe.directory '*' && \
    # Create backups directory
    mkdir /backups && \
    chmod 777 /backups

WORKDIR /workspaces/ufo-backup

################
# DEVCONTAINER #
################

FROM tools AS devcontainer

CMD ["sleep", "infinity"]

###########
# BUILDER #
###########

FROM tools AS builder

#######################
# PRODUCTION (DEBIAN) #
#######################

FROM debian:trixie-slim AS production

# Environment variables
ENV TZ=Etc/UTC

# Build time variables
ARG DEBIAN_FRONTEND=noninteractive
