#!/usr/bin/env bash
# Real local Git remotes; fake Go/systemd/HTTP. No real services or ports touched.
set -euo pipefail
ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
TEST_DIR="$(mktemp -d /tmp/paletica-autoupdate-test.XXXXXX)"
trap 'rm -rf -- "$TEST_DIR"' EXIT
export TEST_ROOT="$TEST_DIR" GIT_CONFIG_NOSYSTEM=1 GIT_TERMINAL_PROMPT=0
export GIT_AUTHOR_NAME=Test GIT_AUTHOR_EMAIL=test@example.invalid
export GIT_COMMITTER_NAME=Test GIT_COMMITTER_EMAIL=test@example.invalid
mkdir -p "$TEST_DIR/tools" "$TEST_DIR/source/deploy" "$TEST_DIR/source/resources" "$TEST_DIR/source/docs"
cp "$ROOT_DIR/.gitattributes" "$TEST_DIR/source/.gitattributes"
cp "$ROOT_DIR"/deploy/{update-main.sh,render-service.sh,paletica.service} "$TEST_DIR/source/deploy/"
printf '/bin/\n/data/\n/paletica.env\n' > "$TEST_DIR/source/.gitignore"
printf 'baseline\n' > "$TEST_DIR/source/resources/levels.json"
cat > "$TEST_DIR/fake-paletica" <<'CLI'
#!/usr/bin/env bash
set -eu
VERSION='@VERSION@'
printf 'cli %s\n' "$*" >> "$TEST_ROOT/actions"
case "$1" in
 version) echo "$VERSION" ;;
 validate)
   if [[ -f "$TEST_ROOT/reject-content" ]]; then echo 'Incompatible level' >&2; exit 1; fi ;;
 publish)
   if [[ -f "$TEST_ROOT/fail-publish" ]]; then exit 1; fi
   cp resources/levels.json data/content/published ;;
 *) exit 1 ;;
esac
CLI
cat > "$TEST_DIR/tools/go" <<'GO'
#!/usr/bin/env bash
set -eu
printf 'go %s\n' "$*" >> "$TEST_ROOT/actions"
[[ ! -f "$TEST_ROOT/fail-build" ]] || exit 1
if [[ "$1" == build ]]; then
 while [[ $# -gt 0 ]]; do
   if [[ "$1" == -o ]]; then shift; OUTPUT="$1"; fi
   shift
 done
 sed "s/@VERSION@/$(git rev-parse --short=12 HEAD)/g" "$TEST_ROOT/fake-paletica" > "$OUTPUT"
 chmod 0755 "$OUTPUT"
fi
GO
cat > "$TEST_DIR/tools/systemctl" <<'SYSTEMCTL'
#!/usr/bin/env bash
set -eu
printf 'systemctl %s\n' "$*" >> "$TEST_ROOT/actions"
if [[ "$1" == restart && -f "$TEST_ROOT/fail-restart" ]]; then
 rm "$TEST_ROOT/fail-restart"
 exit 1
fi
SYSTEMCTL
cat > "$TEST_DIR/tools/curl" <<'CURL'
#!/usr/bin/env bash
set -eu
if [[ "${*: -1}" == */version ]]; then
 printf '{"version":"%s"}\n' "$(./bin/paletica version)"
else
 echo '{"status":"ok"}'
fi
CURL
for TOOL in flock systemd-analyze; do printf '#!/bin/sh\nexit 0\n' > "$TEST_DIR/tools/$TOOL"; done
cat > "$TEST_DIR/tools/sudo" <<'SUDO'
#!/usr/bin/env bash
[[ "${1:-}" != -n ]] || shift
exec "$@"
SUDO
chmod 0755 "$TEST_DIR/tools/"*
export PATH="$TEST_DIR/tools:$PATH"
export PALETICA_UNIT_DIR="$TEST_DIR/units"
mkdir -p "$PALETICA_UNIT_DIR"
printf 'original service\n' > "$PALETICA_UNIT_DIR/paletica.service"
cd "$TEST_DIR/source"
git init -q -b main
git add .
git commit -qm baseline
BASE="$(git rev-parse HEAD)"
git init -q --bare "$TEST_DIR/remote.git"
git remote add origin "$TEST_DIR/remote.git"
git push -q origin main
git clone -q -b main "$TEST_DIR/remote.git" "$TEST_DIR/checkout with space"
cd "$TEST_DIR/checkout with space"
mkdir -p bin data/content/releases/"$(printf '%064d' 0)"
printf '%064d\n' 0 > data/content/current
printf 'baseline\n' > data/content/published
printf 'PALETICA_LISTEN=127.0.0.1:8092\nPALETICA_RESOURCES=data/content\n' > paletica.env
sed "s/@VERSION@/${BASE:0:12}/g" "$TEST_DIR/fake-paletica" > bin/paletica
chmod 0755 bin/paletica
cp deploy/update-main.sh bin/.autoupdate-runner.sh
printf '%s\n' "$BASE" > bin/.autoupdate-applied
run() { bash bin/.autoupdate-runner.sh > "$TEST_DIR/output" 2>&1; }
fail() { echo "FAIL: $*" >&2; cat "$TEST_DIR/output" >&2; exit 1; }
commit_remote() {
 ( cd "$TEST_DIR/source"; git add .; git commit -qm "$1"; git push -q origin main )
}
: > "$TEST_DIR/actions"
run || fail 'unchanged remote'
[[ ! -s "$TEST_DIR/actions" ]] || fail 'unchanged remote ran commands'
echo 'PASS: unchanged main is a no-op'
printf 'level two\n' >> "$TEST_DIR/source/resources/levels.json"
commit_remote content
run || fail 'content update'
cmp resources/levels.json data/content/published || fail 'content not published'
! grep -qE '^go |^systemctl ' "$TEST_DIR/actions" || fail 'content restarted/rebuilt server'
echo 'PASS: content is published without build or restart'
printf 'documentation\n' > "$TEST_DIR/source/docs/test.md"
commit_remote docs
: > "$TEST_DIR/actions"
run || fail 'docs update'
! grep -qE '^go |^systemctl ' "$TEST_DIR/actions" || fail 'docs restarted server'
echo 'PASS: documentation does not restart server'
mkdir -p "$TEST_DIR/source/internal"
printf 'code one\n' > "$TEST_DIR/source/internal/example.go"
commit_remote code
cp bin/paletica "$TEST_DIR/old-binary"
cp data/content/published "$TEST_DIR/old-content"
touch "$TEST_DIR/fail-build"
if run; then fail 'failed test accepted'; fi
cmp bin/paletica "$TEST_DIR/old-binary" || fail 'build failure replaced binary'
cmp data/content/published "$TEST_DIR/old-content" || fail 'build failure published content'
rm "$TEST_DIR/fail-build"
: > "$TEST_DIR/actions"
run || fail 'retry after failure with HEAD already updated'
grep -q '^systemctl restart paletica' "$TEST_DIR/actions" || fail 'code did not restart'
[[ "$(bin/paletica version)" == "$(git rev-parse --short=12 HEAD)" ]] || fail 'wrong binary'
echo 'PASS: failed build preserves binary/content; same commit retries successfully'
printf 'code two\n' >> "$TEST_DIR/source/internal/example.go"
commit_remote rollback
cp bin/paletica "$TEST_DIR/old-binary"
cp "$PALETICA_UNIT_DIR/paletica.service" "$TEST_DIR/old-unit"
cp data/content/published "$TEST_DIR/old-content"
touch "$TEST_DIR/fail-restart"
if run; then fail 'failed restart accepted'; fi
cmp bin/paletica "$TEST_DIR/old-binary" || fail 'binary not rolled back'
cmp "$PALETICA_UNIT_DIR/paletica.service" "$TEST_DIR/old-unit" || fail 'unit not rolled back'
cmp data/content/published "$TEST_DIR/old-content" || fail 'restart failure published content'
run || fail 'retry after rollback'
echo 'PASS: failed start rolls back binary/unit before publishing; next tick retries'
printf 'next content\n' >> "$TEST_DIR/source/resources/levels.json"
commit_remote publish-retry
cp bin/.autoupdate-applied "$TEST_DIR/applied-before"
touch "$TEST_DIR/fail-publish"
if run; then fail 'failed publication accepted'; fi
cmp bin/.autoupdate-applied "$TEST_DIR/applied-before" || fail 'failed publication marked applied'
rm "$TEST_DIR/fail-publish"
run || fail 'publication did not retry at the same commit'
cmp resources/levels.json data/content/published || fail 'publication retry lost content'
echo 'PASS: failed publication is retried without a new push'
printf 'bad content\n' >> "$TEST_DIR/source/resources/levels.json"
commit_remote incompatible
cp data/content/published "$TEST_DIR/old-content"
touch "$TEST_DIR/reject-content"
: > "$TEST_DIR/actions"
if run; then fail 'incompatible content accepted'; fi
cmp data/content/published "$TEST_DIR/old-content" || fail 'incompatible content published'
! grep -qE '^go |^systemctl ' "$TEST_DIR/actions" || fail 'incompatible content changed runtime'
rm "$TEST_DIR/reject-content"
run || fail 'retry after compatible content restored'
echo 'PASS: incompatible content leaves the running service and catalog intact'
printf 'local edit\n' >> docs/test.md
if run; then fail 'dirty checkout accepted'; fi
git restore docs/test.md
echo 'PASS: local changes are never overwritten'
git switch -q -c other
if run; then fail 'other branch accepted'; fi
git switch -q main
echo 'PASS: updater requires main'
( cd "$TEST_DIR/source"; git reset -q --hard "$BASE"; mkdir -p docs; printf 'new history\n' > docs/rewrite.md; git add .; git commit -qm rewrite; git push -q --force origin main )
HEAD_BEFORE="$(git rev-parse HEAD)"
if run; then fail 'rewritten history accepted'; fi
[[ "$(git rev-parse HEAD)" == "$HEAD_BEFORE" ]] || fail 'rewritten remote changed checkout'
echo 'PASS: rewritten/divergent remote history is refused'
