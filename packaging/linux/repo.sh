#!/usr/bin/env bash
set -euo pipefail

# Adds one channel to the package site from a folder of packages:
#   packaging/linux/repo.sh <packages> <site> <stable|testing> <site url>
# Signs with GPG_KEY_FILE and RSA_KEY_FILE. Needs docker, each index is made by
# the tools of the distro that reads it.
packages=$(realpath "$1") channel=$3 url=$4
mkdir -p "$2"
site=$(realpath "$2")
here=$(realpath "$(dirname "$0")")

index() {
    docker run --rm -e CHANNEL="$channel" -e URL="$url" -e OWNER="$(id -u):$(id -g)" \
        -v "$packages:/packages:ro" -v "$site:/site" -v "$here:/scripts:ro" \
        -v "$(realpath "$GPG_KEY_FILE"):/keys/gpg:ro" -v "$(realpath "$RSA_KEY_FILE"):/keys/nzlauncher.rsa:ro" \
        "$1" sh "/scripts/index-$2.sh"
}
index debian:13-slim deb-rpm
index alpine:3.23 apk
index ghcr.io/void-linux/void-glibc xbps
