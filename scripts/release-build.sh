#!/bin/sh

set -eu

VERSION="${VERSION:-dev}"
OUTPUT_DIR="${OUTPUT_DIR:-dist/releases/$VERSION}"
TARGETS="${TARGETS:-darwin/amd64 darwin/arm64 linux/amd64}"
ROOT_DIR="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
TMP_DIR="$ROOT_DIR/dist/tmp/$VERSION"
SOURCE_DATE_EPOCH="${SOURCE_DATE_EPOCH:-$(git -C "$ROOT_DIR" log -1 --format=%ct)}"

case "$VERSION" in ''|.|..|*[!A-Za-z0-9._-]*) printf '%s\n' 'invalid release version' >&2; exit 1 ;; esac
case "$SOURCE_DATE_EPOCH" in ''|*[!0-9]*) printf '%s\n' 'invalid SOURCE_DATE_EPOCH' >&2; exit 1 ;; esac

cd "$ROOT_DIR"
rm -rf "$TMP_DIR"
mkdir -p "$TMP_DIR" "$ROOT_DIR/$OUTPUT_DIR"

for target in $TARGETS; do
	goos="${target%/*}"
	goarch="${target#*/}"
	stage_dir="$TMP_DIR/faultline_${VERSION}_${goos}_${goarch}"
	archive_path="$ROOT_DIR/$OUTPUT_DIR/faultline_${VERSION}_${goos}_${goarch}.tar.gz"

	mkdir -p "$stage_dir"
	CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
		go build \
			-trimpath \
			-ldflags "-s -w -X main.version=$VERSION" \
			-o "$stage_dir/faultline" \
			./cmd

	mkdir -p "$stage_dir/playbooks"
	cp -R "$ROOT_DIR/playbooks/bundled" "$stage_dir/playbooks/bundled"
	cp "$ROOT_DIR/README.md" "$stage_dir/README.md"

	go run ./tools/release-archive --src "$stage_dir" --out "$archive_path" --epoch "$SOURCE_DATE_EPOCH"
	printf '%s\n' "built $archive_path"
done

go run ./tools/release-archive --checksums "$ROOT_DIR/$OUTPUT_DIR"
