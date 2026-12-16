#!/bin/sh
set -e

# Apply pending database migrations before starting the app, restoring the
# pre-consolidation image behavior (CMD ["task", "servem"]).
if [ -z "$PBW_POSTGRES_CONN_STRING" ]; then
  echo "PBW_POSTGRES_CONN_STRING is not set" >&2
  exit 1
fi

goose -dir /usr/local/share/pgbackweb/migrations postgres "$PBW_POSTGRES_CONN_STRING" up

exec /usr/local/bin/pgbackweb "$@"
