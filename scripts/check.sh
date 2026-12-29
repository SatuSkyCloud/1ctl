#!/usr/bin/env bash
# Fast check of the files that differ from origin/main: committed, uncommitted
# and untracked. CI stays the full check.
#
#   ./scripts/check.sh
#
# Exit codes: 0  everything that ran passed, or nothing changed
#             1  a check failed (the failures are listed last)
#             75 nothing failed, but some checks could not run
#
# It changes no file in the checkout and downloads nothing. Tests get an empty
# home folder and a dead proxy, so they cannot use your login or reach a backend.
set -uo pipefail

BASE_REF=${CHECK_BASE:-origin/main}
BUDGET=${CHECK_BUDGET_SECONDS:-120}
LOCK_WAIT=${CHECK_LOCK_WAIT_SECONDS:-60}
MIN_FREE_GB=${CHECK_MIN_FREE_GB:-5}
INCOMPLETE=75

cannot_run() {
  echo "check.sh: could not run: $*"
  exit "$INCOMPLETE"
}

cd "$(dirname "${BASH_SOURCE[0]}")/.." || exit "$INCOMPLETE"

command -v git >/dev/null 2>&1 || cannot_run "git is not installed"
base=$(git merge-base HEAD "$BASE_REF" 2>/dev/null) ||
  cannot_run "$BASE_REF is not available here; run 'git fetch origin main'"

changed=$({
  git diff --name-only --no-renames "$base"
  git ls-files --others --exclude-standard
} | sort -u)
if [ -z "$changed" ]; then
  echo "check.sh: no changes"
  exit 0
fi

# One run at a time per machine, whichever worktree it starts from. Without a
# lock tool the check still runs, only unprotected.
if [ -z "${CHECK_LOCKED:-}" ]; then
  lock="/tmp/1ctl-check.$(id -u).lock"
  if command -v flock >/dev/null 2>&1; then
    CHECK_LOCKED=1 exec flock -w "$LOCK_WAIT" -E "$INCOMPLETE" "$lock" bash scripts/check.sh
  elif command -v lockf >/dev/null 2>&1; then
    CHECK_LOCKED=1 exec lockf -k -t "$LOCK_WAIT" "$lock" bash scripts/check.sh
  fi
fi

tmp=$(mktemp -d) || cannot_run "no temporary directory"
trap 'rm -rf "$tmp"' EXIT
log=$tmp/log
failed=""
skipped=""

skip() {
  echo "SKIP  $1: $2"
  skipped="$skipped  - $1: $2"$'\n'
}

# step <name> <command...>: runs one check inside what is left of the budget.
# The command may be a shell function, which is quick and runs without a limit.
step() {
  local name=$1 left=$((BUDGET - SECONDS)) status
  shift
  if [ "$left" -le 0 ]; then
    skip "$name" "the ${BUDGET}s budget is used up"
    return
  fi
  if [ "$(type -t "$1")" != function ] && command -v timeout >/dev/null 2>&1; then
    timeout "$left" "$@" >"$log" 2>&1
  else
    "$@" >"$log" 2>&1
  fi
  status=$?
  case $status in
  0) echo "ok    $name" ;;
  "$INCOMPLETE") skip "$name" "$(tail -n 1 "$log")" ;;
  124) skip "$name" "did not finish within the ${BUDGET}s budget" ;;
  *)
    echo "FAIL  $name"
    # The useful lines first (test failures, file:line errors), then the end.
    { grep -E '^(--- FAIL|FAIL|panic:)|\.go:[0-9]+' "$log" | head -n 30; tail -n 15 "$log"; } |
      awk '!seen[$0]++' | sed 's/^/      /'
    failed="$failed  - $name"$'\n'
    ;;
  esac
}

# Reads file names, prints the ones that still exist.
existing() { while IFS= read -r f; do [ ! -f "$f" ] || printf '%s\n' "$f"; done; }

changed_files=$(existing <<<"$changed")
changed_go=$(grep '\.go$' <<<"$changed_files")

check_format() {
  local files
  files=$(printf '%s\n' "$changed_go" | tr '\n' '\0' | xargs -0 gofmt -l) || return 1
  [ -z "$files" ] || { printf 'not formatted, run gofmt -w on:\n%s\n' "$files"; return 1; }
}

# Copies the changed files, so an ignored local file such as .env is not read.
check_secrets() {
  mkdir -p "$tmp/scan"
  while IFS= read -r f; do
    mkdir -p "$tmp/scan/$(dirname "$f")" && cp "$f" "$tmp/scan/$f"
  done <<<"$changed_files"
  (cd "$tmp/scan" && gitleaks dir . --redact --no-banner --no-color --verbose)
}

# The rules of auto-release.yml for the version it would tag.
check_release_notes() {
  local version tag
  version=$(awk '/^## Version / { print $3; exit }' RELEASE_NOTES.md)
  tag="v${version#v}"
  if [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
    echo "the first '## Version' in RELEASE_NOTES.md is not a version: '$version'"
    return 1
  fi
  if [ "$version" != "$(git show "$base:RELEASE_NOTES.md" | awk '/^## Version / { print $3; exit }')" ] &&
    git rev-parse -q --verify "refs/tags/$tag" >/dev/null; then
    echo "$tag is already released; use a new version"
    return 1
  fi
}

# Exit 1 means lint issues. Any other code means the tool itself did not work,
# for example because it was built with an older Go than go.mod asks for.
check_lint() {
  local status
  # shellcheck disable=SC2086 # one argument per directory
  golangci-lint run --allow-parallel-runners $go_dirs
  status=$?
  [ "$status" -gt 1 ] || return "$status"
  echo "golangci-lint could not run (exit $status); CI installs v2.8.0"
  return "$INCOMPLETE"
}

# Reports only findings on lines this change adds or edits. Other gosec versions
# than the one in ci.yaml report findings on old code that CI accepts.
check_gosec() {
  local findings status dirs
  dirs=$(sed -e 's|[^/]*$||' -e 's|^|./|' <<<"$changed_go" | sort -u)
  # shellcheck disable=SC2086 # one argument per directory
  findings=$(gosec -quiet -fmt golint $dirs 2>"$tmp/gosec.err")
  status=$?
  if [ "$status" -ne 0 ] && ! grep -q '(Rule:' <<<"$findings"; then
    echo "gosec could not run (exit $status)"
    return "$INCOMPLETE"
  fi
  {
    # shellcheck disable=SC2046 # one argument per file
    git diff -U0 --no-renames --no-color --no-ext-diff --src-prefix=a/ --dst-prefix=b/ "$base" -- '*.go' |
      awk '/^\+\+\+ b\// { file = substr($0, 7) }
           /^@@/ { split(substr($3, 2), at, ","); count = at[2] == "" ? 1 : at[2]
                   if (count > 0) print "R\t" file "\t" at[1] "\t" at[1] + count - 1 }'
    git ls-files --others --exclude-standard -- '*.go' | awk '{ print "R\t" $0 "\t1\t999999999" }'
    printf '%s\n' "$findings"
  } | awk -F '\t' -v root="$PWD/" '
    $1 == "R" { n++; file[n] = $2; from[n] = $3; to[n] = $4; next }
    index($0, root) == 1 {
      finding = substr($0, length(root) + 1)
      split(finding, part, ":"); line = part[2] + 0
      for (i = 1; i <= n; i++)
        if (file[i] == part[1] && line >= from[i] && line <= to[i]) { print finding; bad = 1; break }
    }
    END { exit bad }'
}

step_if_installed() {
  local tool=$1
  shift
  if command -v "$tool" >/dev/null 2>&1; then step "$@"; else skip "$1" "$tool is not installed"; fi
}

[ -z "$changed_files" ] || step_if_installed gitleaks "secret scan" check_secrets

if grep -qx 'RELEASE_NOTES.md' <<<"$changed_files"; then
  step "release notes" check_release_notes
fi

workflows=$(grep -E '^(examples/cicd-github-actions/)?\.github/workflows/.*\.ya?ml$' <<<"$changed_files")
# shellcheck disable=SC2086 # one argument per file
[ -z "$workflows" ] || step_if_installed actionlint "workflow lint" actionlint $workflows

# Everything below needs Go. A deleted Go file counts as a change too.
go_steps() {
  if ! command -v go >/dev/null 2>&1; then
    skip "Go checks" "go is not installed"
    return
  fi
  [ -z "$changed_go" ] || step "gofmt" check_format

  local free_gb
  free_gb=$(df -Pk . | awk 'NR == 2 { print int($4 / 1048576) }')
  if [ "${free_gb:-0}" -lt "$MIN_FREE_GB" ]; then
    skip "vet, contracts, lint, gosec, tests" "only ${free_gb} GB of disk is free (needs ${MIN_FREE_GB})"
    return
  fi
  export GOPROXY=off
  if grep -qE 'GOPROXY=off|toolchain not available' <<<"$(go list -deps -test ./... 2>&1 >/dev/null)"; then
    skip "vet, contracts, lint, gosec, tests" "Go modules are missing; run 'go mod download'"
    return
  fi

  # Packages of the root module that hold a changed file and have Go code without
  # a build tag. A file in testdata belongs to the package above it.
  go_dirs=$(grep -E '^(cmd|internal)/' <<<"$changed" | sed -e 's|/testdata/.*|/|' -e 's|/[^/]*$||' -e 's|^|./|' | sort -u |
    while IFS= read -r d; do
      [ -z "$(go list -e -f '{{if or .GoFiles .TestGoFiles .XTestGoFiles}}yes{{end}}' "$d" 2>/dev/null)" ] || echo "$d"
    done)
  # The API tests read the vendored endpoint list.
  if grep -q '^contracts/backend-client-endpoints' <<<"$changed"; then
    go_dirs=$(printf '%s\n' "$go_dirs" ./internal/api | grep . | sort -u)
  fi

  # The whole module, because a changed package can break the ones that use it.
  step "vet" go vet -p 2 ./...
  # CI never compiles the integration tests, so a broken one goes unnoticed.
  step "vet integration tests" go vet -p 2 -tags=integration ./internal/integration
  step "generated contracts" go run -p 2 ./cmd/contractgen --check
  [ -z "$go_dirs" ] || step_if_installed golangci-lint "lint" check_lint
  [ -z "$changed_go" ] || step_if_installed gosec "gosec on changed lines" check_gosec

  mkdir -p "$tmp/home"
  local safe=(env -u SATUSKY_API_KEY -u SATUSKY_API_URL -u SATUSKY_PROFILE -u SATUSKY_CHAT_SKILL -u APP_ENV
    -u NO_PROXY -u no_proxy -u https_proxy -u http_proxy
    HTTPS_PROXY=http://127.0.0.1:9 HTTP_PROXY=http://127.0.0.1:9
    GOENV="$(go env GOENV)" GOCACHE="$(go env GOCACHE)" GOPATH="$(go env GOPATH)" GOMODCACHE="$(go env GOMODCACHE)"
    HOME="$tmp/home" SATUSKY_BACKEND_MANIFEST="$PWD/contracts/backend-client-endpoints.json")
  # shellcheck disable=SC2086 # one argument per directory
  [ -z "$go_dirs" ] || step "tests of changed packages" "${safe[@]}" go test -p 2 $go_dirs
  if grep -q '^examples/cicd-github-actions/.*\(\.go\|go\.mod\)$' <<<"$changed"; then
    step "tests of the CI example" "${safe[@]}" go -C examples/cicd-github-actions test -p 2 ./...
  fi
}

if grep -qE '\.go$|^go\.(mod|sum)$|^contracts/|^internal/|^cmd/|^examples/cicd-github-actions/go\.mod$' <<<"$changed"; then
  go_steps
fi

echo
if [ -n "$failed" ]; then
  printf 'check.sh: FAILED\n%s' "$failed"
  [ -z "$skipped" ] || printf 'not run:\n%s' "$skipped"
  exit 1
fi
if [ -n "$skipped" ]; then
  printf 'check.sh: nothing failed, but not run:\n%s' "$skipped"
  exit "$INCOMPLETE"
fi
echo "check.sh: passed (${SECONDS}s)"
