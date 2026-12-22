#!/usr/bin/env bash
# Regression check using the real systemd parser; no services are installed.
set -euo pipefail
ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
command -v systemd-analyze >/dev/null
TEST_DIR="$(mktemp -d /tmp/paletica-systemd-test.XXXXXX)"
trap 'rm -rf -- "$TEST_DIR"' EXIT
for NAME in plain 'space % amp&'; do
  CHECKOUT="$TEST_DIR/$NAME"
  mkdir -p "$CHECKOUT/deploy" "$CHECKOUT/bin"
  cp "$ROOT_DIR/deploy/render-service.sh" "$ROOT_DIR/deploy/paletica.service" "$ROOT_DIR/deploy/paletica-update.service" "$CHECKOUT/deploy/"
  cp "$ROOT_DIR/deploy/paletica.env" "$CHECKOUT/paletica.env"
  printf '#!/bin/sh\nexit 0\n' > "$CHECKOUT/bin/paletica"
  chmod 0755 "$CHECKOUT/bin/paletica"
  bash "$CHECKOUT/deploy/render-service.sh" > "$TEST_DIR/paletica-check.service"
  systemd-analyze verify "$TEST_DIR/paletica-check.service"
  cp "$ROOT_DIR/deploy/update-main.sh" "$CHECKOUT/bin/.autoupdate-runner.sh"
  bash "$CHECKOUT/deploy/render-service.sh" paletica-update.service > "$TEST_DIR/paletica-update.service"
  cp "$ROOT_DIR/deploy/paletica-update.timer" "$TEST_DIR/paletica-update.timer"
  systemd-analyze verify "$TEST_DIR/paletica-update.service" "$TEST_DIR/paletica-update.timer"
  # Verify the old quoted WorkingDirectory reproduces the reported failure.
  sed 's|^WorkingDirectory=\(.*\)$|WorkingDirectory="\1"|' \
    "$TEST_DIR/paletica-check.service" > "$TEST_DIR/paletica-legacy.service"
  if systemd-analyze verify "$TEST_DIR/paletica-legacy.service" > "$TEST_DIR/legacy.log" 2>&1; then
    echo 'Regression check failed: quoted WorkingDirectory was accepted.' >&2
    exit 1
  fi
  grep -q 'WorkingDirectory' "$TEST_DIR/legacy.log"
  printf 'PASS: systemd parsed current unit and rejected legacy quoting (%s)\n' "$NAME"
done
