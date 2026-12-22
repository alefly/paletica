#!/usr/bin/env bash
# Explicit one-time operation authorized for the test server; never run on players' catalogs.
set -euo pipefail
[[ "${1:-}" == --confirm-test-reset ]] || { echo 'Usage: bash deploy/reset-test-catalog.sh --confirm-test-reset' >&2; exit 1; }
PROJECT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$PROJECT_DIR"
SUDO=(); if [[ ${EUID} -ne 0 ]]; then SUDO=(sudo); fi
if systemctl is-active --quiet paletica-update.timer; then echo 'Stop paletica-update.timer and paletica-update.service first.' >&2; exit 1; fi
exec 9>bin/.deploy.lock
flock -n 9 || { echo 'Another deployment is running.' >&2; exit 1; }
CONTENT="$(sed -n 's/^PALETICA_RESOURCES=//p' paletica.env | tail -n 1)"
CONTENT="${CONTENT:-data/content}"
[[ "$CONTENT" == data/content || "$CONTENT" == "$PROJECT_DIR/data/content" ]] || { echo 'Custom resource path: make an explicit backup/reset manually.' >&2; exit 1; }
CONTENT="$PROJECT_DIR/data/content"
[[ -d "$CONTENT" && ! -L "$CONTENT" ]] || { echo 'Expected existing data/content directory.' >&2; exit 1; }
NEXT="$(mktemp -d "$PROJECT_DIR/data/.test-content-XXXXXX")"
BACKUP="$PROJECT_DIR/data/content.before-starlit-$(date +%Y%m%d-%H%M%S)-${RANDOM}"
[[ ! -e "$BACKUP" ]] || exit 1
MOVED=0
cleanup() {
 result=$?
 if [[ "$MOVED" == 1 ]]; then
  echo 'Activation failed; restoring previous test catalog.' >&2
  if [[ -d "$CONTENT" ]]; then mv "$CONTENT" "$NEXT.failed"; fi
  mv "$BACKUP" "$CONTENT"
  "${SUDO[@]}" systemctl start paletica || true
 fi
 if [[ -d "$NEXT" ]]; then rm -rf -- "$NEXT"; fi
 exit "$result"
}
trap cleanup EXIT
./bin/paletica validate --source resources
./bin/paletica publish --source resources --resources "$NEXT"
"${SUDO[@]}" systemctl stop paletica
mv "$CONTENT" "$BACKUP"
MOVED=1
mv "$NEXT" "$CONTENT"
"${SUDO[@]}" systemctl start paletica
curl --fail --silent --show-error --retry 10 --retry-connrefused --retry-delay 1 --max-time 3 http://127.0.0.1:8092/healthz
MOVED=0
printf '\nTest catalog replaced. Previous catalog retained at %s\n' "$BACKUP"
