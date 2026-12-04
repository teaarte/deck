#!/usr/bin/env bash
# sign-release.sh <version> <commit> <out> <file>...: release.json and release.json.sig signed by DECK_RELEASE_KEY,
# with sha256sum, jq and openssl 3 only; DECK_RELEASE_PUB is the public key the seed must match.
set -euo pipefail

[[ $# -ge 4 ]] || { echo "usage: sign-release.sh <version> <commit> <out> <file>..." >&2; exit 2; }
version=$1 commit=$2 out=$3
shift 3
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "sign-release: $version is not vMAJOR.MINOR.PATCH" >&2; exit 1; }
[[ -n "${DECK_RELEASE_PUB:-}" ]] || { echo "sign-release: DECK_RELEASE_PUB, deck's public key, is empty" >&2; exit 1; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
# An ed25519 seed is a PKCS#8 key of 48 bytes: this fixed prefix of 16, then the 32 of the seed.
printf '\x30\x2e\x02\x01\x00\x30\x05\x06\x03\x2b\x65\x70\x04\x22\x04\x20' > "$work/key.der"
printf '%s' "${DECK_RELEASE_KEY:-}" | tr -d ' \n' | base64 -d >> "$work/key.der" 2>/dev/null || true
[[ $(wc -c < "$work/key.der") -eq 48 ]] || { echo "sign-release: DECK_RELEASE_KEY is not an ed25519 seed in base64" >&2; exit 1; }
pub=$(openssl pkey -inform DER -in "$work/key.der" -pubout -outform DER | tail -c 32 | base64)
if [[ "$pub" != "$(printf '%s' "$DECK_RELEASE_PUB" | tr -d ' \n')" ]]; then
  echo "sign-release: DECK_RELEASE_KEY is not the key whose public half deck holds" >&2
  exit 1
fi

for f in "$@"; do
  jq -n --arg name "$(basename "$f")" --argjson size "$(wc -c < "$f" | tr -d ' ')" \
    --arg sha256 "$(sha256sum < "$f" | cut -d' ' -f1)" '{name: $name, size: $size, sha256: $sha256}'
done | jq -s --arg version "$version" --arg commit "$commit" \
  '{version: $version, commit: $commit, files: .} | if .commit == "" then del(.commit) else . end' > "$out/release.json"

openssl pkeyutl -sign -keyform DER -inkey "$work/key.der" -rawin -in "$out/release.json" -out "$work/sig"
base64 -w0 < "$work/sig" > "$out/release.json.sig"
echo >> "$out/release.json.sig"
