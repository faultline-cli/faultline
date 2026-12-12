#!/bin/sh

# Keep the script entry point on exactly the same gates as make release-check.
set -eu
ROOT_DIR="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
VERSION="${VERSION:-dev}"
WITH_DOCKER="${WITH_DOCKER:-0}"
case "$VERSION" in ''|.|..|*[!A-Za-z0-9._-]*) printf '%s\n' 'invalid release version' >&2; exit 1 ;; esac
cd "$ROOT_DIR"
exec make release-check VERSION="$VERSION" WITH_DOCKER="$WITH_DOCKER"
