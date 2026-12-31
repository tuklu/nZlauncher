#!/usr/bin/env bash
set -euo pipefail

# Builds both binaries for the machine it runs on:
#   packaging/linux/binaries.sh <version> <out>
version=${1#v} out=$2
mkdir -p "$out"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$out/nzlauncher" ./cmd/nzlauncher
CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o "$out/nzlauncher-gtk" ./cmd/nzlauncher-gtk
