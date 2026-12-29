#!/usr/bin/env bash
# Stop hook: Claude may finish only when scripts/check.sh does not fail.
#
# Exit 2 sends Claude back with the message on stderr. After three failed tries
# on one request it lets Claude stop, so a check that cannot pass never traps a
# session. CI is still the gate. Anything except a real failure (no changes, a
# missing tool, a full disk) lets Claude stop as well.
set -uo pipefail

MAX_TRIES=3
input=$(cat 2>/dev/null || true)

cd "${CLAUDE_PROJECT_DIR:-$(dirname "${BASH_SOURCE[0]}")/../..}" 2>/dev/null || exit 0
[ -f scripts/check.sh ] || exit 0
command -v git >/dev/null 2>&1 || exit 0
state=$(git rev-parse --absolute-git-dir 2>/dev/null)/claude-stop-hook || exit 0
mkdir -p "$state" 2>/dev/null || exit 0

# Shown to the user, not to Claude. Fixed text only, so it is always valid JSON.
tell_user() {
  printf '{"systemMessage": "%s"}\n' "$1"
  exit 0
}

# A paused session is not a finished one: background agents may still be editing.
if grep -qE '"type"[[:space:]]*:[[:space:]]*"(subagent|workflow|teammate)"' <<<"$input"; then
  exit 0
fi

# The work in this checkout. The same content is not checked twice, so
# a question asked after a finished change does not start a build.
fingerprint=$({
  git rev-parse HEAD origin/main
  git diff HEAD
  git ls-files --others --exclude-standard | while IFS= read -r f; do
    echo "$f"
    git hash-object -- "$f"
  done
} 2>/dev/null | git hash-object --stdin)
[ "$fingerprint" != "$(cat "$state/settled" 2>/dev/null)" ] || exit 0

session=$(sed -nE 's/.*"session_id"[[:space:]]*:[[:space:]]*"([A-Za-z0-9_-]+)".*/\1/p' <<<"$input" | head -n 1)
tries_file="$state/tries-${session:-unknown}"
# false means the user sent a new request, so the count starts again.
if ! grep -qE '"stop_hook_active"[[:space:]]*:[[:space:]]*true' <<<"$input"; then
  rm -f "$tries_file"
fi

output=$(bash scripts/check.sh </dev/null 2>&1)
status=$?

if [ "$status" -eq 0 ]; then
  echo "$fingerprint" >"$state/settled"
  rm -f "$tries_file"
  exit 0
fi
if [ "$status" -ne 1 ]; then
  rm -f "$tries_file"
  tell_user "scripts/check.sh could not run every check. Run it by hand to see why."
fi

echo try >>"$tries_file"
if [ "$(wc -l <"$tries_file")" -gt "$MAX_TRIES" ]; then
  echo "$fingerprint" >"$state/settled"
  rm -f "$tries_file"
  tell_user "scripts/check.sh still fails after $MAX_TRIES tries. The work is not ready to push."
fi

# Claude Code treats exit 2 with empty stdout and 'No such file' on stderr as a
# broken hook, so stdout must not be empty.
echo "checks failed"
{
  tail -n 60 <<<"$output" | tail -c 6000
  echo
  echo "Fix the cause. If a check is wrong or needs something you cannot reach, say so instead of working around it."
} >&2
exit 2
