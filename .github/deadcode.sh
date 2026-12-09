#!/usr/bin/env bash
# deadcode.sh fails on the functions go.mod's pinned deadcode finds no caller of, tests as roots, on Linux and darwin
# both: a function only one of them builds a caller of is live.
set -euo pipefail
cd "$(dirname "$0")/.."
dc=$(go tool -n deadcode)
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
for os in linux darwin; do
  GOOS=$os "$dc" -test ./... | sort >"$t/$os"
done
dead=$(comm -12 "$t/linux" "$t/darwin")
if [ -n "$dead" ]; then
  echo "functions nothing calls:"
  echo "$dead"
  exit 1
fi
