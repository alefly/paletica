#!/usr/bin/env bash
# Run in the checkout as the same account that should run the service.
# sudo is used only for installing systemd/nginx files and managing systemd.
set -euo pipefail
PROJECT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$PROJECT_DIR"
if command -v go >/dev/null 2>&1; then GO_BIN="$(command -v go)";
elif [[ -x /usr/local/go/bin/go ]]; then GO_BIN=/usr/local/go/bin/go;
else echo 'Go 1.25+ is required on the server.' >&2; exit 1; fi
for command in git id install systemctl systemd-analyze curl sed tail flock; do
  command -v "$command" >/dev/null || { echo "Missing command: $command" >&2; exit 1; }
done
SUDO=()
if [[ ${EUID} -ne 0 ]]; then command -v sudo >/dev/null; SUDO=(sudo); fi
mkdir -p bin
exec 9>bin/.deploy.lock
flock -n 9 || { echo 'Another deployment is running.' >&2; exit 1; }
UNIT_FILE="$(mktemp --suffix=.service "$PROJECT_DIR/bin/paletica-XXXXXX")"
trap 'rm -f -- "$UNIT_FILE"' EXIT
# No account is created: id -u/id -g refer to the current deployment account.
bash deploy/render-service.sh > "$UNIT_FILE"
if [[ ! -e paletica.env ]]; then
  if [[ -r /etc/paletica/paletica.env ]]; then
    # Preserve the content path if the previous installer was already used.
    cp /etc/paletica/paletica.env paletica.env
  else
    cp deploy/paletica.env paletica.env
  fi
fi
LISTEN_ADDR="$(sed -n 's/^PALETICA_LISTEN=//p' paletica.env | tail -n 1)"
CONTENT_DIR="$(sed -n 's/^PALETICA_RESOURCES=//p' paletica.env | tail -n 1)"
LISTEN_ADDR="${LISTEN_ADDR:-127.0.0.1:8092}"
CONTENT_DIR="${CONTENT_DIR:-data/content}"
if [[ "$CONTENT_DIR" != /* ]]; then CONTENT_DIR="$PROJECT_DIR/$CONTENT_DIR"; fi
DB_URL="$(sed -n 's/^PALETICA_DATABASE_URL=//p' paletica.env | tail -n 1 | tr -d '\r')"
VERSION="$(git rev-parse --short=12 HEAD 2>/dev/null || printf development)"
"$GO_BIN" test ./...
"$GO_BIN" vet ./...
CGO_ENABLED=0 "$GO_BIN" build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o bin/paletica.new ./cmd/paletica
if [[ -n "$DB_URL" ]]; then PALETICA_DATABASE_URL="$DB_URL" ./bin/paletica.new migrate; fi
./bin/paletica.new validate --source resources
if [[ ! -e "$CONTENT_DIR/current" ]]; then
  ./bin/paletica.new publish --source resources --resources "$CONTENT_DIR"
else
  CURRENT="$(tr -d '\r\n' < "$CONTENT_DIR/current")"
  [[ "$CURRENT" =~ ^[a-f0-9]{64}$ ]] || { echo 'Invalid active catalog pointer.' >&2; exit 1; }
  ./bin/paletica.new validate --source "$CONTENT_DIR/releases/$CURRENT" --previous "$CONTENT_DIR"
fi
if [[ -f bin/paletica ]] && ! cmp -s bin/paletica bin/paletica.new; then cp -p bin/paletica bin/paletica.previous; fi
mv -f bin/paletica.new bin/paletica
# Check the actual generated unit and executable before replacing the live unit.
systemd-analyze verify "$UNIT_FILE"
"${SUDO[@]}" install -m 0644 "$UNIT_FILE" /etc/systemd/system/paletica.service
"${SUDO[@]}" install -d -m 0755 /etc/nginx/snippets
"${SUDO[@]}" install -m 0644 deploy/paletica-proxy.conf /etc/nginx/snippets/paletica-proxy.conf
"${SUDO[@]}" systemctl daemon-reload
"${SUDO[@]}" systemctl enable paletica
"${SUDO[@]}" systemctl restart paletica
curl --fail --silent --show-error --retry 10 --retry-connrefused --retry-delay 1 \
  --max-time 3 "http://$LISTEN_ADDR/healthz"
printf '\nPaletica runs as %s from %s. See docs/DEPLOY.md for Caddy/nginx and automatic updates.\n' "$(id -un)" "$PROJECT_DIR"
