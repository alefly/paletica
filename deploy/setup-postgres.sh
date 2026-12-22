#!/usr/bin/env bash
# Existing local Ubuntu PostgreSQL; creates only this project's DB/login role.
# No OS account, PostgreSQL installation, global config or other DB is modified.
set -euo pipefail
umask 077
PROJECT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$PROJECT_DIR"
[[ ${EUID} -eq 0 ]] || { echo 'Run as the existing root deployment account.' >&2; exit 1; }
for tool in psql runuser openssl flock; do command -v "$tool" >/dev/null || { echo "Missing command: $tool" >&2; exit 1; }; done
if command -v go >/dev/null 2>&1; then GO_BIN="$(command -v go)";
elif [[ -x /usr/local/go/bin/go ]]; then GO_BIN=/usr/local/go/bin/go;
else echo 'Go 1.25+ is required.' >&2; exit 1; fi
mkdir -p bin
exec 9>bin/.deploy.lock
flock -w 1200 9 || { echo 'A deployment is still running.' >&2; exit 1; }
[[ -f paletica.env ]] || cp deploy/paletica.env paletica.env
DB_URL="$(sed -n 's/^PALETICA_DATABASE_URL=//p' paletica.env | tail -n 1 | tr -d '\r')"
if [[ -z "$DB_URL" ]]; then
 DB_PORT="${PALETICA_PGPORT:-5432}"
 [[ "$DB_PORT" =~ ^[0-9]{1,5}$ && "$DB_PORT" -ge 1 && "$DB_PORT" -le 65535 ]] || { echo 'Invalid PALETICA_PGPORT.' >&2; exit 1; }
 PG_ADMIN=(runuser -u postgres -- psql --no-psqlrc --set ON_ERROR_STOP=1 --port "$DB_PORT" --dbname postgres)
 ROLE_EXISTS="$("${PG_ADMIN[@]}" -Atc "SELECT count(*) FROM pg_roles WHERE rolname='paletica_stats'")"
 DB_EXISTS="$("${PG_ADMIN[@]}" -Atc "SELECT count(*) FROM pg_database WHERE datname='paletica_stats'")"
 PASSWORD_FILE="$PROJECT_DIR/bin/.postgres-bootstrap-password"
 if [[ ! -f "$PASSWORD_FILE" ]]; then
  [[ "$ROLE_EXISTS" == 0 && "$DB_EXISTS" == 0 ]] || { echo 'paletica_stats DB or role already exists. Configure its PALETICA_DATABASE_URL in paletica.env; existing credentials will not be changed.' >&2; exit 1; }
  openssl rand -hex 32 > "$PASSWORD_FILE"
 fi
 PASSWORD="$(cat "$PASSWORD_FILE")"
 [[ "$PASSWORD" =~ ^[a-f0-9]{64}$ ]] || { echo 'Invalid bootstrap password file.' >&2; exit 1; }
 if [[ "$ROLE_EXISTS" == 0 ]]; then
  # Password travels through stdin, not the command line or console.
  printf "CREATE ROLE paletica_stats LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '%s';\n" "$PASSWORD" | "${PG_ADMIN[@]}"
 fi
 if [[ "$DB_EXISTS" == 0 ]]; then
  "${PG_ADMIN[@]}" -c 'CREATE DATABASE paletica_stats OWNER paletica_stats'
 fi
 OWNER="$("${PG_ADMIN[@]}" -Atc "SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname='paletica_stats'")"
 [[ "$OWNER" == paletica_stats ]] || { echo 'Existing DB has a different owner; refusing changes.' >&2; exit 1; }
 "${PG_ADMIN[@]}" -c 'REVOKE ALL ON DATABASE paletica_stats FROM PUBLIC'
 DB_URL="postgresql://paletica_stats:$PASSWORD@127.0.0.1:$DB_PORT/paletica_stats?sslmode=disable"
 ENV_TEMP="$(mktemp "$PROJECT_DIR/bin/.paletica-env-XXXXXX")"
 sed '/^PALETICA_DATABASE_URL=/d' paletica.env > "$ENV_TEMP"
 printf '\nPALETICA_DATABASE_URL=%s\n' "$DB_URL" >> "$ENV_TEMP"
 chmod 0600 "$ENV_TEMP"
 mv -f "$ENV_TEMP" paletica.env
 unset PASSWORD
fi
VERSION="$(git rev-parse --short=12 HEAD)"
CGO_ENABLED=0 "$GO_BIN" build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o bin/paletica.dbsetup ./cmd/paletica
PALETICA_DATABASE_URL="$DB_URL" ./bin/paletica.dbsetup migrate
PALETICA_DATABASE_URL="$DB_URL" ./bin/paletica.dbsetup stats-check
chmod 0600 paletica.env
rm -f -- "$PROJECT_DIR/bin/.postgres-bootstrap-password"
echo 'Statistics DB configured. Run bash deploy/install.sh to activate real storage.'
