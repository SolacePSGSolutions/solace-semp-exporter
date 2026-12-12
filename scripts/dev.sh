#!/usr/bin/env bash
# Dev tasks. The only place that knows how to build/test/lint/scan this repo.
# CI calls task names only. Keep dev.ps1 behaviourally identical.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
LOG_DIR="$SCRIPT_DIR/logs"
DIST="$REPO_ROOT/dist"
mkdir -p "$LOG_DIR"
cd "$REPO_ROOT"

export NO_COLOR=1

# Toolchain parity with CI: when go.mod carries a `toolchain` directive it is
# the single pin, and GOTOOLCHAIN makes any go binary honour it exactly. Set
# only when unset, so an exported value wins. Non-Go stacks pin via
# rust-toolchain.toml or .tool-versions instead.
if [ -z "${GOTOOLCHAIN:-}" ] && [ -f "$REPO_ROOT/go.mod" ]; then
  t="$(sed -n 's/^toolchain //p' "$REPO_ROOT/go.mod")"
  [ -n "$t" ] && export GOTOOLCHAIN="$t"
fi

# --- output helpers ---------------------------------------------------------
c() { printf '\033[%sm%s\033[0m\n' "$1" "$2"; }
step() { c '1;36' "==> $*"; }
ok()   { c '1;32' "ok: $*"; }
warn() { c '1;33' "warn: $*"; }
die()  { c '1;31' "error: $*"; exit 1; }

now() { date +%Y-%m-%dT%H:%M:%S%z; }

# Truncate this task's log with a header, then everything tees onto it.
log_begin() {
  printf '=== %s | %s ===\n' "$(now)" "$1" > "$LOG_DIR/$1.log"
}

# finish <task> <exit-code> <elapsed-seconds>
finish() {
  local task=$1 code=$2 secs=$3 status
  if [ "$code" -eq 0 ]; then status=OK; else status="FAILED (exit $code)"; fi
  printf '%s | %s | %ss | %s\n' "$(now)" "$task" "$secs" "$status" \
    | tee -a "$LOG_DIR/$task.log"
}

# Strip ANSI/CSI so logs stay readable plain text.
strip_csi() { sed -E $'s/\x1b\\[[0-9;?]*[a-zA-Z]//g'; }

# run <task> <cmd...> -- tees combined output, returns the command's code.
run() {
  local task=$1; shift
  "$@" 2>&1 | strip_csi | tee -a "$LOG_DIR/$task.log"
  return "${PIPESTATUS[0]}"
}

# --- target resolution ------------------------------------------------------
# CI sets TARGET_OS/TARGET_ARCH; unset means host. Translate to the toolchain's
# own form here and nowhere else.
host_os()   { uname -s | tr '[:upper:]' '[:lower:]'; }
host_arch() { case "$(uname -m)" in x86_64|amd64) echo amd64;; aarch64|arm64) echo arm64;; *) uname -m;; esac; }
T_OS="${TARGET_OS:-$(host_os)}"
T_ARCH="${TARGET_ARCH:-$(host_arch)}"
BIN_NAME="$(basename "$REPO_ROOT")-$T_OS-$T_ARCH"
[ "$T_OS" = "windows" ] && BIN_NAME="$BIN_NAME.exe"

# --- project ----------------------------------------------------------------
CMD_PKG=./cmd/solace-semp-exporter
VERSION_PKG=solace_semp_exporter/internal/version
PROM_VERSION_PKG=github.com/prometheus/common/version
IMAGE_REPO="$(basename "$REPO_ROOT")"
COMPOSE_FILE="$REPO_ROOT/test/oauth/docker-compose.yaml"

# logline <task> <text> -- one line to the console and to the task's log.
logline() { printf '%s\n' "$2" | tee -a "$LOG_DIR/$1.log"; }

# The git tag is the version, as-is (v1.2.3). An exported VERSION wins, so a
# release never depends on `git describe` seeing history; a local build
# describes the work tree. The stamps reach the linker and docker as arguments,
# so each one is held to a plain charset before anything runs.
VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || true)}"
COMMIT="${COMMIT:-$(git rev-parse --short HEAD 2>/dev/null || true)}"
BUILD_DATE="${BUILD_DATE:-$(date -u +%Y-%m-%d)}"
[ -n "$VERSION" ] || VERSION=dev
[ -n "$COMMIT" ] || COMMIT=unknown
check_stamp() {
  case "$2" in
    [A-Za-z0-9]*) ;;
    *) die "$1 '$2' must start with a letter or digit; export a plain value such as v1.2.3" ;;
  esac
  case "$2" in
    *[!A-Za-z0-9._+-]*) die "$1 '$2' has characters outside [A-Za-z0-9._+-]; export a plain value such as v1.2.3" ;;
  esac
}
check_stamp VERSION "$VERSION"
check_stamp COMMIT "$COMMIT"
check_stamp BUILD_DATE "$BUILD_DATE"
# Images drop the leading v (registry convention); a docker tag has no '+'.
IMAGE_TAG="${VERSION#v}"
IMAGE_TAG="${IMAGE_TAG//+/-}"

# internal/version backs solace_exporter_build_info and --version;
# prometheus/common/version backs the "Build context" startup log line. Both
# are fed the same three stamps so they cannot disagree.
LDFLAGS="-s -w"
LDFLAGS="$LDFLAGS -X $VERSION_PKG.Version=$VERSION -X $VERSION_PKG.Commit=$COMMIT -X $VERSION_PKG.BuildDate=$BUILD_DATE"
LDFLAGS="$LDFLAGS -X $PROM_VERSION_PKG.Version=$VERSION -X $PROM_VERSION_PKG.Revision=$COMMIT -X $PROM_VERSION_PKG.BuildDate=$BUILD_DATE"

# The coverage floor is the last total a PASSING run recorded: every run
# writes the floor it inherited first and its own total only when it passed,
# so the last `floor:` line is the bar. Read now -- log_begin truncates cov.log
# before task_cov runs.
PREV_FLOOR="$(sed -n 's/^floor: \([0-9.][0-9.]*\)% .*/\1/p' "$LOG_DIR/cov.log" 2>/dev/null | tail -n 1)"

# --- tasks ------------------------------------------------------------------
task_build() {
  mkdir -p "$DIST"
  run build env CGO_ENABLED=0 GOOS="$T_OS" GOARCH="$T_ARCH" \
    go build -trimpath -ldflags "$LDFLAGS" -o "$DIST/$BIN_NAME" "$CMD_PKG"
}

task_vet() {
  local code=0 out
  run vet go vet ./... || code=$?
  # gofmt -l exits 0 either way, so a listed file is the failure.
  out="$("$(go env GOROOT)/bin/gofmt" -l . 2>&1)" || code=1
  if [ -n "$out" ]; then
    logline vet 'gofmt: these files are not formatted (fix with gofmt -w):'
    logline vet "$out"
    code=1
  fi
  # go.mod and go.sum must already be tidy; -diff reports without writing.
  run vet go mod tidy -diff || code=$?
  # Pinned as go.mod tool directives, so the toolchain pin applies to them too.
  run vet go tool staticcheck ./... || code=$?
  run vet go tool errcheck ./... || code=$?
  return $code
}

# go_test <task> [extra go test flags...] -- the suite, under the race detector
# wherever a C compiler exists. CI must not pass without it.
go_test() {
  local task=$1; shift
  if command -v gcc >/dev/null 2>&1; then
    run "$task" env CGO_ENABLED=1 go test -race -count=1 "$@" ./...
  elif [ -n "${CI:-}" ]; then
    logline "$task" "error: go test: no gcc on PATH, and CI must run the race detector"
    return 1
  else
    logline "$task" "go test: -race skipped, no gcc on PATH"
    run "$task" go test -count=1 "$@" ./...
  fi
}

task_test() {
  # With cov queued in this invocation the suite runs once, there.
  if [ -n "${COV_QUEUED:-}" ]; then
    logline test "suite: skipped here, cov runs it"
    return 0
  fi
  go_test test
}

task_cov() {
  local prof="$REPO_ROOT/coverage.out" html="$REPO_ROOT/coverage.html" total
  if [ -n "$PREV_FLOOR" ]; then logline cov "floor: ${PREV_FLOOR}% (inherited)"; fi
  go_test cov -covermode=atomic -coverprofile="$prof" || return $?
  run cov go tool cover -html="$prof" -o "$html" || return $?
  total="$(go tool cover -func="$prof" | awk '/^total:/ { sub(/%/, "", $NF); print $NF }')"
  if [ -z "$total" ]; then
    logline cov "cov: no total in the coverage profile $prof"
    return 1
  fi
  logline cov "coverage total: ${total}%"
  if [ -n "$PREV_FLOOR" ] && awk -v n="$total" -v f="$PREV_FLOOR" 'BEGIN { exit !(n + 0 < f + 0) }'; then
    logline cov "cov: total ${total}% is below the floor ${PREV_FLOOR}%: add the missing tests, or state the drop in the change and delete scripts/logs/cov.log"
    return 1
  fi
  logline cov "floor: ${total}% (recorded)"
}

# The image is Linux. A Windows-container daemon (the windows runner) or no
# daemon at all cannot build or scan it.
DOCKER_WHY=""
has_linux_docker() {
  local t
  command -v docker >/dev/null 2>&1 || { DOCKER_WHY="docker not on PATH"; return 1; }
  t="$(docker info --format '{{.OSType}}' 2>&1 | head -n 1)"
  [ "$t" = linux ] && return 0
  DOCKER_WHY="docker info: $t"
  return 1
}

# no_linux_docker <task> -- fatal on a Linux CI runner, which always has a
# daemon; a logged skip anywhere else.
no_linux_docker() {
  local msg="no linux-container docker daemon ($DOCKER_WHY)"
  if [ -n "${CI:-}" ] && [ "$(host_os)" = linux ]; then
    logline "$1" "error: $msg"
    return 1
  fi
  logline "$1" "$msg; skipping the image step"
  return 0
}

# build_image <log-task> -- the actual build, logged under the calling task so
# a standalone `scan` never appends to a stale image.log.
build_image() {
  run "$1" docker build --progress=plain \
    --build-arg "VERSION=$VERSION" --build-arg "COMMIT=$COMMIT" --build-arg "BUILD_DATE=$BUILD_DATE" \
    -t "$IMAGE_REPO:$IMAGE_TAG" "$REPO_ROOT"
}

task_image() {
  if ! has_linux_docker; then no_linux_docker image; return $?; fi
  build_image image
}

# trivy natively when it is on PATH, otherwise the container. --pull=always
# matters more than the tag: without it docker reuses whatever :latest resolved
# to months ago -- unpinned AND stale. The docker.sock mount lets the
# containerised trivy see the image just built locally.
trivy_image() {
  if command -v trivy >/dev/null 2>&1; then
    run scan trivy image --quiet --exit-code 1 --severity HIGH,CRITICAL --ignore-unfixed "$1"
  else
    run scan docker run --rm --pull=always -e NO_COLOR=1 \
      -v /var/run/docker.sock:/var/run/docker.sock \
      aquasec/trivy:latest image --quiet --exit-code 1 \
      --severity HIGH,CRITICAL --ignore-unfixed "$1"
  fi
}

# One task, every applicable check. FATAL on fixable CVEs.
#  1. govulncheck through the go.mod tool directive (`go tool`, never
#     `go run pkg@version`, which ignores the toolchain pin). It reports only
#     vulnerabilities the code actually calls.
#  2. trivy over a freshly built image, never a stale one.
task_scan() {
  local code=0
  run scan go tool govulncheck ./... || code=$?
  if ! has_linux_docker; then
    no_linux_docker scan || code=$?
    return $code
  fi
  build_image scan || return $?
  trivy_image "$IMAGE_REPO:$IMAGE_TAG" || code=$?
  return $code
}

# The compose stack is the OAuth end-to-end check: Keycloak, a broker, the
# exporter built from this tree, and a one-shot scrape check whose exit code is
# the verdict.
task_up() {
  local id status
  run up docker compose -f "$COMPOSE_FILE" up --build --wait --wait-timeout 600 || return $?
  id="$(docker compose -f "$COMPOSE_FILE" ps -aq check_metric_scrape 2>/dev/null | head -n 1)"
  status="$(docker inspect -f '{{.State.ExitCode}}' "$id" 2>&1 | head -n 1)"
  logline up "check_metric_scrape exit code: $status"
  [ "$status" = 0 ]
}
task_down() { run down docker compose -f "$COMPOSE_FILE" down; }

# Local only: the graph is a developer artifact, not a CI output.
task_graphify() {
  [ -n "${CI:-}" ] && { warn "graphify is local-only; skipping in CI"; return 0; }
  command -v graphify >/dev/null || { warn "graphify not on PATH; skipping"; return 0; }
  run graphify graphify update .
}

# --- dispatch ---------------------------------------------------------------
ALL="build vet test"
FULL="build vet test cov image scan graphify"

usage() {
  cat <<EOF
usage: $(basename "$0") <task>...

  build vet test cov scan image up down graphify
  all   = $ALL            (what CI runs, as: all cov scan)
  full  = $FULL           (pre-tag sweep)
EOF
}

expand() {
  case "$1" in
    all)  echo "$ALL" ;;
    full) echo "$FULL" ;;
    *)    echo "$1" ;;
  esac
}

[ $# -eq 0 ] && { usage; exit 0; }
case "${1:-}" in -h|--help|help) usage; exit 0 ;; esac

TASKS=""
for a in "$@"; do TASKS="$TASKS $(expand "$a")"; done

# Every name is checked before anything runs, so a typo late in the list fails
# at once rather than after the tasks ahead of it.
COV_QUEUED=""
for task in $TASKS; do
  type "task_$task" >/dev/null 2>&1 || die "unknown task: $task"
  if [ "$task" = cov ]; then COV_QUEUED=1; fi
done

FAILED=0
for task in $TASKS; do
  step "$task"
  log_begin "$task"
  start=$SECONDS
  code=0
  "task_$task" || code=$?
  finish "$task" "$code" "$((SECONDS - start))"
  if [ "$code" -ne 0 ]; then
    FAILED=1
    warn "$task failed; stopping"
    break   # build/vet/test/scan are all fatal
  fi
  ok "$task"
done
exit "$FAILED"
