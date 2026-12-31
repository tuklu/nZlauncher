#!/usr/bin/env bash
set -euo pipefail

# Packages the two binaries in a folder:
#   packaging/linux/package.sh <version> <amd64|arm64> <binaries> <out> <deb|rpm|apk|xbps>...
# Signing happens in repo.sh. xbps needs docker.
version=${1#v} arch=$2 binaries=$(realpath "$3") out=$4
shift 4
mkdir -p "$out"
out=$(realpath "$out")
cd "$(dirname "$0")/../.."

rm -rf stage && mkdir stage
trap 'rm -rf stage' EXIT
install -m755 "$binaries"/nzlauncher{,-gtk} stage/
stage/nzlauncher man | gzip -9n > stage/nzlauncher.1.gz
stage/nzlauncher completion zsh > stage/_nzlauncher
stage/nzlauncher completion bash > stage/nzlauncher.bash
stage/nzlauncher completion fish > stage/nzlauncher.fish

export VERSION=$version ARCH=$arch
for format in "$@"; do
    if [[ $format == xbps ]]; then
        docker run --rm -v "$PWD:/src:ro" -v "$out:/out" ghcr.io/void-linux/void-glibc \
            sh /src/packaging/linux/xbps.sh "$version" "$arch" "$(id -u):$(id -g)"
        continue
    fi
    for name in nzlauncher nzlauncher-gtk; do
        go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2 package \
            -f "packaging/linux/$name.yaml" -p "$format" -t "$out/"
    done
done
# GitHub turns a ~ in the name of a release file into a dot
for file in "$out"/*~*; do
    [[ ! -e $file ]] || mv "$file" "${file//\~/.}"
done
