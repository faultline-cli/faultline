#!/bin/sh

set -eu

VERSION="${VERSION:-dev}"
OUTPUT_DIR="${OUTPUT_DIR:-dist/releases/$VERSION}"
TARGET="${TARGET:-$(go env GOOS)/$(go env GOARCH)}"
ROOT_DIR="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
TMP_DIR="$(mktemp -d)"

cleanup() {
	rm -rf "$TMP_DIR"
}

trap cleanup EXIT INT TERM

goos="${TARGET%/*}"
goarch="${TARGET#*/}"
archive_path="$ROOT_DIR/$OUTPUT_DIR/faultline_${VERSION}_${goos}_${goarch}.tar.gz"

if [ ! -f "$archive_path" ]; then
	printf '%s\n' "release archive not found: $archive_path" >&2
	exit 1
fi

if command -v sha256sum >/dev/null 2>&1; then
	(cd "$ROOT_DIR/$OUTPUT_DIR" && sha256sum -c SHA256SUMS)
else
	(cd "$ROOT_DIR/$OUTPUT_DIR" && shasum -a 256 -c SHA256SUMS)
fi

tar -C "$TMP_DIR" -xzf "$archive_path"
stage_dir="$TMP_DIR/faultline_${VERSION}_${goos}_${goarch}"
binary_path="$stage_dir/faultline"

if [ ! -x "$binary_path" ]; then
	printf '%s\n' "release binary is missing or not executable: $binary_path" >&2
	exit 1
fi

ROOT_DIR="$ROOT_DIR" \
BINARY="$binary_path" \
FAULTLINE_PLAYBOOK_DIR="$stage_dir/playbooks/bundled" \
sh "$ROOT_DIR/scripts/cli-smoke.sh"
