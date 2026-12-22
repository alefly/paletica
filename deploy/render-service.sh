#!/usr/bin/env bash
# Render the system service for the actual current account and checkout path.
set -euo pipefail
PROJECT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
if [[ "$PROJECT_DIR" == *$'\n'* || "$PROJECT_DIR" == *$'\r'* ]]; then
  echo 'The checkout path cannot contain line breaks.' >&2
  exit 1
fi
PATH_DIR="${PROJECT_DIR//%/%%}"
UNIT_DIR="${PROJECT_DIR//\\/\\\\}"
UNIT_DIR="${UNIT_DIR//\"/\\\"}"
UNIT_DIR="${UNIT_DIR//%/%%}"
EXEC_DIR="${UNIT_DIR//\$/\$\$}"
escape_sed() { printf '%s' "$1" | sed 's/[\\&|]/\\&/g'; }
sed -e "s|@USER@|$(id -u)|g" \
    -e "s|@GROUP@|$(id -g)|g" \
    -e "s|@PATH_DIR@|$(escape_sed "$PATH_DIR")|g" \
    -e "s|@EXEC_DIR@|$(escape_sed "$EXEC_DIR")|g" \
    "$PROJECT_DIR/deploy/paletica.service"
