#!/bin/sh
set -eu
ROOT_DIR="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
mkdir -p "$ROOT_DIR/dist"
TMP_DIR="$(mktemp -d "$ROOT_DIR/dist/repro.XXXXXX")"
trap 'rm -rf "$TMP_DIR"' EXIT
trap 'exit 1' INT TERM
REL_DIR="${TMP_DIR#"$ROOT_DIR"/}"
cd "$ROOT_DIR"
for run in first second; do
	VERSION="${VERSION:-repro}" \
	TARGETS="${TARGETS:-$(go env GOOS)/$(go env GOARCH)}" \
	OUTPUT_DIR="$REL_DIR/$run" sh ./scripts/release-build.sh
done
cmp "$TMP_DIR/first/SHA256SUMS" "$TMP_DIR/second/SHA256SUMS"
printf '%s\n' 'release archives are byte-reproducible'
