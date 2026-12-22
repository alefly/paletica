#!/usr/bin/env bash
# Pass only the DB URL value, never source/execute the env file or echo secrets.
set -euo pipefail
PROJECT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$PROJECT_DIR"
case "${1:-}" in migrate|stats-check) ;; *) echo 'Usage: bash deploy/stats.sh migrate|stats-check' >&2; exit 1 ;; esac
DB_URL="$(sed -n 's/^PALETICA_DATABASE_URL=//p' paletica.env | tail -n 1 | tr -d '\r')"
[[ -n "$DB_URL" ]] || { echo 'PALETICA_DATABASE_URL is not configured.' >&2; exit 1; }
PALETICA_DATABASE_URL="$DB_URL" ./bin/paletica "$@"
