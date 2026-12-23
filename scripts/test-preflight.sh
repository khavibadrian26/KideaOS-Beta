#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Exercise the real dependency order without touching services or APT.
set -euo pipefail
cd "$(dirname "$0")"
source ./install-kidea.sh
sandbox="$(mktemp -d)"
trap 'rm -rf "$sandbox"' EXIT
WORK_DIR="$sandbox"
ARCH=amd64

prepare_bundle() { echo verified >> "$sandbox/trace"; }
backup_existing_install() { echo backup >> "$sandbox/trace"; exit 42; }
install_payload() { echo payload >> "$sandbox/trace"; exit 43; }
ensure_service_user_and_dirs() { echo account >> "$sandbox/trace"; exit 44; }
docker() { return 1; }
ss() { printf '%s' "${LISTENER:-}"; }
systemctl() {
  if [[ "$1" == show ]]; then echo 4321; return 0; fi
  echo service >> "$sandbox/trace"
  exit 45
}
apt-get() {
  echo apt >> "$sandbox/trace"
  echo "$APT_ERROR" >&2
  return 100
}

# Don't run the tested function as an if-condition. Bash would disable errexit.
expect_exit() {
  local expected="$1" rc
  shift
  set +e
  (set -e; "$@") > "$sandbox/out" 2>&1
  rc=$?
  set -e
  if (( rc != expected )); then
    cat "$sandbox/out" >&2
    echo "Expected status $expected, got $rc for $*" >&2
    exit 1
  fi
}

for APT_ERROR in 'Err: cdrom://Debian Release' 'network unavailable'; do
  : > "$sandbox/trace"
  expect_exit 1 perform_install
  [[ "$(cat "$sandbox/trace")" == $'verified\napt' ]]
  grep -q 'Berkas KIDEA belum diubah' "$sandbox/out"
  if [[ "$APT_ERROR" == *cdrom* ]]; then grep -q 'Nonaktifkan sumber cdrom:' "$sandbox/out"; fi
done

LISTENER='LISTEN users:(("other",pid=5000,fd=1))'
expect_exit 1 check_listener
grep -q -- '--port' "$sandbox/out"
LISTENER='LISTEN users:(("kidead",pid=4321,fd=1))'
expect_exit 0 check_listener
LISTENER+=$'\nLISTEN users:(("other",pid=5001,fd=2))'
expect_exit 1 check_listener
LISTENER=''
INSTALL_DOCKER=0
INSTALL_SAMBA=0
: > "$sandbox/trace"
expect_exit 42 perform_install
[[ "$(cat "$sandbox/trace")" == $'verified\nbackup' ]]

# EXIT must restore on explicit errors, not just an ERR trap on the top level.
restore_backup() { echo restore >> "$sandbox/trace"; }
fail_after_backup() {
  WORK_DIR="$sandbox/transient"
  mkdir "$WORK_DIR"
  trap cleanup EXIT
  ROLLBACK_ARMED=1
  die 'expected test failure'
}
expect_exit 1 fail_after_backup
[[ ! -d "$sandbox/transient" && "$(tail -1 "$sandbox/trace")" == restore ]]
echo 'PASS installer preflight, dependency failure, port ownership and rollback'
