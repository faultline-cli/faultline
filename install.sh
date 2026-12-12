#!/bin/sh

set -eu

REPO="${REPO:-faultline-cli/faultline}"
API_ROOT="${API_ROOT:-https://api.github.com/repos/$REPO}"
RELEASE_ROOT="${RELEASE_ROOT:-https://github.com/$REPO/releases/download}"
VERSION="${VERSION:-}"
PREFIX="${PREFIX:-/usr/local}"
BIN_DIR="${BIN_DIR:-$PREFIX/bin}"
LIB_DIR="${LIB_DIR:-$PREFIX/lib/faultline}"
TMP_DIR="$(mktemp -d)"
install_dir=""
wrapper_tmp=""
sudo_prefix=""

as_root() {
	if [ -n "$sudo_prefix" ]; then "$sudo_prefix" "$@"; else "$@"; fi
}
cleanup() {
	if [ -n "$install_dir" ]; then as_root rm -rf "$install_dir"; fi
	if [ -n "$wrapper_tmp" ]; then as_root rm -f "$wrapper_tmp"; fi
	rm -rf "$TMP_DIR"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

need_cmd() {
	if ! command -v "$1" >/dev/null 2>&1; then
		printf '%s\n' "missing required command: $1" >&2
		exit 1
	fi
}

case "$(uname -s)" in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	*) printf '%s\n' "unsupported operating system: $(uname -s)" >&2; exit 1 ;;
esac
case "$(uname -m)" in
	x86_64|amd64) arch=amd64 ;;
	arm64|aarch64) arch=arm64 ;;
	*) printf '%s\n' "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac
case "$os/$arch" in
	linux/amd64|darwin/amd64|darwin/arm64) ;;
	*) printf '%s\n' "no published Faultline release is available for $os/$arch" >&2; exit 1 ;;
esac

for cmd in curl tar mktemp sed dirname awk cp chmod mv; do need_cmd "$cmd"; done
if command -v sha256sum >/dev/null 2>&1; then
	hash_tool=sha256sum
elif command -v shasum >/dev/null 2>&1; then
	hash_tool=shasum
else
	printf '%s\n' 'sha256sum or shasum is required to verify the release' >&2
	exit 1
fi

if [ -z "$VERSION" ]; then
	if ! curl -fsSL "$API_ROOT/releases/latest" -o "$TMP_DIR/latest-release.json"; then
		printf '%s\n' 'could not resolve the latest Faultline release; set VERSION=<tag> explicitly' >&2
		exit 1
	fi
	VERSION="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$TMP_DIR/latest-release.json" | head -n 1)"
fi
case "$VERSION" in ''|.|..|*[!A-Za-z0-9._-]*) printf '%s\n' 'invalid release version' >&2; exit 1 ;; esac

archive_name="faultline_${VERSION}_${os}_${arch}.tar.gz"
archive_path="$TMP_DIR/$archive_name"
stage_dir="$TMP_DIR/faultline_${VERSION}_${os}_${arch}"
printf '%s\n' "Downloading $RELEASE_ROOT/$VERSION/$archive_name"
curl -fL "$RELEASE_ROOT/$VERSION/$archive_name" -o "$archive_path"
curl -fL "$RELEASE_ROOT/$VERSION/SHA256SUMS" -o "$TMP_DIR/SHA256SUMS"
expected="$(awk -v name="$archive_name" '$2 == name {print $1}' "$TMP_DIR/SHA256SUMS")"
case "$expected" in ''|*[!0-9a-f]*) printf '%s\n' 'invalid or missing release checksum' >&2; exit 1 ;; esac
if [ "${#expected}" -ne 64 ]; then printf '%s\n' 'invalid release checksum length' >&2; exit 1; fi
if [ "$hash_tool" = sha256sum ]; then
	actual="$(sha256sum "$archive_path" | awk '{print $1}')"
else
	actual="$(shasum -a 256 "$archive_path" | awk '{print $1}')"
fi
if [ "$actual" != "$expected" ]; then printf '%s\n' 'release checksum mismatch; nothing was installed' >&2; exit 1; fi

tar -C "$TMP_DIR" -xzf "$archive_path"
if [ ! -x "$stage_dir/faultline" ] || [ ! -d "$stage_dir/playbooks/bundled" ]; then
	printf '%s\n' 'downloaded archive is missing the binary or bundled playbooks' >&2
	exit 1
fi

# Never remove the previous installation before the new release is complete.
# Immutable version directories also make concurrent installations safe.
if ! mkdir -p "$BIN_DIR" "$LIB_DIR/versions" 2>/dev/null || [ ! -w "$BIN_DIR" ] || [ ! -w "$LIB_DIR/versions" ]; then
	need_cmd sudo
	sudo_prefix=sudo
	as_root mkdir -p "$BIN_DIR" "$LIB_DIR/versions"
fi
install_dir="$(as_root mktemp -d "$LIB_DIR/versions/${VERSION}.XXXXXX")"
as_root cp "$stage_dir/faultline" "$install_dir/faultline"
as_root cp -R "$stage_dir/playbooks" "$install_dir/playbooks"
as_root chmod 755 "$install_dir" "$install_dir/faultline"

shell_quote() {
	printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"
}
{
	printf '%s\n' '#!/bin/sh'
	printf 'export FAULTLINE_PLAYBOOK_DIR=%s\n' "$(shell_quote "$install_dir/playbooks/bundled")"
	printf 'exec %s "$@"\n' "$(shell_quote "$install_dir/faultline")"
} > "$TMP_DIR/faultline-wrapper"
# A fully staged version can be retained even if wrapper publication fails.
# In particular, signals cannot remove a directory after it becomes active.
install_dir=""
wrapper_tmp="$(as_root mktemp "$BIN_DIR/.faultline-wrapper.XXXXXX")"
as_root cp "$TMP_DIR/faultline-wrapper" "$wrapper_tmp"
as_root chmod 755 "$wrapper_tmp"
as_root mv -f "$wrapper_tmp" "$BIN_DIR/faultline"
wrapper_tmp=""
printf '%s\n' "Installed faultline $VERSION to $BIN_DIR/faultline"
printf '%s\n' 'Run: faultline analyze ci.log'
