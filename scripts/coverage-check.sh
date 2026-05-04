#!/usr/bin/env bash
# Enforces a minimum total coverage threshold (default 70%).
set -euo pipefail

THRESHOLD="${THRESHOLD:-70.0}"
PROFILE="${PROFILE:-coverage.out}"

if [[ ! -f "$PROFILE" ]]; then
  echo "coverage profile '$PROFILE' not found" >&2
  exit 2
fi

PCT="$(go tool cover -func="$PROFILE" | awk '/^total:/ {gsub("%","",$3); print $3}')"
echo "Coverage: ${PCT}%  (threshold ${THRESHOLD}%)"

awk -v p="$PCT" -v t="$THRESHOLD" 'BEGIN { exit !(p+0 >= t+0) }' || {
  echo "FAIL: coverage ${PCT}% is below threshold ${THRESHOLD}%" >&2
  exit 1
}
echo "PASS: coverage gate satisfied."
