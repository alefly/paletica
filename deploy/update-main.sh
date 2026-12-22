#!/usr/bin/env bash
# Also installed atomically in bin/ so git merge cannot rewrite a running script.
set -euo pipefail
PROJECT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$PROJECT_DIR"
for tool in git flock timeout curl sed install systemctl systemd-analyze; do
  command -v "$tool" >/dev/null || { echo "Missing command: $tool" >&2; exit 1; }
done
mkdir -p bin
exec 9>bin/.deploy.lock
flock -n 9 || { echo 'Another deployment is running; retry on the next timer tick.'; exit 0; }
[[ "$(git branch --show-current)" == main ]] || { echo 'Automatic updates require branch main.' >&2; exit 1; }
[[ -z "$(git status --porcelain --untracked-files=normal)" ]] || { echo 'Checkout has local changes; automatic update refused.' >&2; exit 1; }
[[ -x bin/paletica && -r paletica.env ]] || { echo 'Run bash deploy/install.sh first.' >&2; exit 1; }
export GIT_TERMINAL_PROMPT=0
# Bound network time and never merge rewritten/divergent history.
timeout 90s git -c http.lowSpeedLimit=1000 -c http.lowSpeedTime=30 fetch --no-tags origin '+refs/heads/main:refs/remotes/origin/main'
TARGET="$(git rev-parse refs/remotes/origin/main)"
git merge-base --is-ancestor HEAD "$TARGET" || { echo 'main diverged from origin/main; refusing automatic update.' >&2; exit 1; }
git merge --ff-only "$TARGET"
APPLIED="$(cat bin/.autoupdate-applied 2>/dev/null || true)"
if [[ "$APPLIED" == "$TARGET" ]]; then echo "Already applied $TARGET"; exit 0; fi
DB_URL="$(sed -n 's/^PALETICA_DATABASE_URL=//p' paletica.env | tail -n 1 | tr -d '\r')"
LISTEN_ADDR="$(sed -n 's/^PALETICA_LISTEN=//p' paletica.env | tail -n 1)"
CONTENT_DIR="$(sed -n 's/^PALETICA_RESOURCES=//p' paletica.env | tail -n 1)"
LISTEN_ADDR="${LISTEN_ADDR:-127.0.0.1:8092}"
CONTENT_DIR="${CONTENT_DIR:-data/content}"
if [[ "$CONTENT_DIR" != /* ]]; then CONTENT_DIR="$PROJECT_DIR/$CONTENT_DIR"; fi
[[ -f "$CONTENT_DIR/current" ]] || { echo 'Published catalog is missing; run install.sh first.' >&2; exit 1; }
# Validate with the installed reader too, so a binary rollback remains possible.
./bin/paletica validate --source resources --previous "$CONTENT_DIR"
BASE_VERSION="$(./bin/paletica version)"
BASE="$(git rev-parse --verify "${BASE_VERSION}^{commit}" 2>/dev/null || true)"
REBUILD=1
if [[ -n "$BASE" ]] && git merge-base --is-ancestor "$BASE" "$TARGET" &&
  git diff --quiet "$BASE" "$TARGET" -- . \
    ':(exclude)resources' ':(exclude)docs' ':(exclude)authoring' \
    ':(exclude)examples' ':(exclude)README.md' ':(exclude)AGENTS.md'; then
  REBUILD=0
fi
SUDO=()
if [[ ${EUID} -ne 0 ]]; then SUDO=(sudo -n); fi
UNIT_DIR="${PALETICA_UNIT_DIR:-/etc/systemd/system}"
WORK="$(mktemp -d "$PROJECT_DIR/bin/.autoupdate-XXXXXX")"
NEEDS_ROLLBACK=0
cleanup() {
  local result=$?
  trap - EXIT
  if [[ "$NEEDS_ROLLBACK" == 1 ]]; then
    rollback || echo 'Rollback health check failed; inspect journalctl -u paletica.' >&2
  fi
  rm -rf -- "$WORK"
  exit "$result"
}
trap cleanup EXIT
trap 'exit 143' TERM
trap 'exit 130' INT
health() {
  curl --fail --silent --show-error --retry 10 --retry-connrefused --retry-delay 1 \
    --connect-timeout 2 --max-time 3 "http://$LISTEN_ADDR/healthz"
}
activate() {
  install -m 0755 "$WORK/paletica" bin/paletica.auto.new || return 1
  mv -f bin/paletica.auto.new bin/paletica || return 1
  "${SUDO[@]}" install -m 0644 "$WORK/paletica.service" "$UNIT_DIR/paletica.service" || return 1
  "${SUDO[@]}" systemctl daemon-reload || return 1
  "${SUDO[@]}" systemctl restart paletica || return 1
  health || return 1
  curl --fail --silent --show-error --max-time 3 "http://$LISTEN_ADDR/version" |
    grep -Fq "\"version\":\"$VERSION\"" || return 1
}
rollback() {
  echo 'New binary did not become healthy; restoring previous binary and service.' >&2
  install -m 0755 "$WORK/paletica.old" bin/paletica.auto.new &&
    mv -f bin/paletica.auto.new bin/paletica || return 1
  "${SUDO[@]}" install -m 0644 "$WORK/paletica.service.old" "$UNIT_DIR/paletica.service" || return 1
  "${SUDO[@]}" systemctl daemon-reload || return 1
  "${SUDO[@]}" systemctl restart paletica || return 1
  health || return 1
}
if [[ "$REBUILD" == 1 ]]; then
  if command -v go >/dev/null 2>&1; then GO_BIN="$(command -v go)";
  elif [[ -x /usr/local/go/bin/go ]]; then GO_BIN=/usr/local/go/bin/go;
  else echo 'Go 1.25+ is required.' >&2; exit 1; fi
  VERSION="$(git rev-parse --short=12 "$TARGET")"
  "$GO_BIN" test ./...
  "$GO_BIN" vet ./...
  CGO_ENABLED=0 "$GO_BIN" build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$WORK/paletica" ./cmd/paletica
  if [[ -n "$DB_URL" ]]; then PALETICA_DATABASE_URL="$DB_URL" "$WORK/paletica" migrate; fi
  CURRENT="$(tr -d '\r\n' < "$CONTENT_DIR/current")"
  [[ "$CURRENT" =~ ^[a-f0-9]{64}$ ]] || { echo 'Invalid active catalog pointer.' >&2; exit 1; }
  "$WORK/paletica" validate --source "$CONTENT_DIR/releases/$CURRENT" --previous "$CONTENT_DIR"
  "$WORK/paletica" validate --source resources --previous "$CONTENT_DIR"
  bash deploy/render-service.sh > "$WORK/paletica.service"
  systemd-analyze verify "$WORK/paletica.service"
  cp -p bin/paletica "$WORK/paletica.old"
  cp -p "$UNIT_DIR/paletica.service" "$WORK/paletica.service.old"
  NEEDS_ROLLBACK=1
  if ! activate; then exit 1; fi
  NEEDS_ROLLBACK=0
  cp -p "$WORK/paletica.old" bin/paletica.previous
else
  echo 'Only content/documentation changed; keeping the running binary.'
fi
# Publication is append-only and atomic. Do it after binary health checks;
# a failed build/start never publishes new content or marks the commit applied.
./bin/paletica publish --source resources --resources "$CONTENT_DIR"
health
install -m 0755 deploy/update-main.sh bin/.autoupdate-runner.sh.new
mv -f bin/.autoupdate-runner.sh.new bin/.autoupdate-runner.sh
printf '%s\n' "$TARGET" > bin/.autoupdate-applied.new
mv -f bin/.autoupdate-applied.new bin/.autoupdate-applied
printf '\nApplied %s (binary restarted: %s).\n' "$TARGET" "$REBUILD"
