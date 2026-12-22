#!/usr/bin/env bash
# Install the timer using the existing deployment account; no user is created.
set -euo pipefail
PROJECT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$PROJECT_DIR"
for tool in git systemctl systemd-analyze install flock; do command -v "$tool" >/dev/null; done
[[ "$(git branch --show-current)" == main ]] || { echo 'Switch the checkout to main first.' >&2; exit 1; }
[[ -x bin/paletica && -r paletica.env ]] || { echo 'Run bash deploy/install.sh first.' >&2; exit 1; }
SUDO=()
if [[ ${EUID} -ne 0 ]]; then SUDO=(sudo); fi
exec 9>bin/.deploy.lock
flock -n 9 || { echo 'Another deployment is running.' >&2; exit 1; }
WORK="$(mktemp -d "$PROJECT_DIR/bin/.enable-autoupdate-XXXXXX")"
trap 'rm -rf -- "$WORK"' EXIT
install -m 0755 deploy/update-main.sh bin/.autoupdate-runner.sh.new
mv -f bin/.autoupdate-runner.sh.new bin/.autoupdate-runner.sh
bash deploy/render-service.sh paletica-update.service > "$WORK/paletica-update.service"
cp deploy/paletica-update.timer "$WORK/paletica-update.timer"
systemd-analyze verify "$WORK/paletica-update.service" "$WORK/paletica-update.timer"
"${SUDO[@]}" install -m 0644 "$WORK/paletica-update.service" /etc/systemd/system/paletica-update.service
"${SUDO[@]}" install -m 0644 "$WORK/paletica-update.timer" /etc/systemd/system/paletica-update.timer
"${SUDO[@]}" systemctl daemon-reload
"${SUDO[@]}" systemctl enable --now paletica-update.timer
printf 'Automatic updates enabled as %s. Check: journalctl -u paletica-update -n 100 --no-pager\n' "$(id -un)"
