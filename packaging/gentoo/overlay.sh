#!/usr/bin/env bash
set -euo pipefail

# Writes a Gentoo overlay with one ebuild for a release:
#   packaging/gentoo/overlay.sh <version> <distfiles> <overlay>
# distfiles holds the release's files under the names the ebuild gives them.
version=${1#v} distfiles=$(realpath "$2") overlay=$3
pv=${version/-/_}
here=$(dirname "$0")
package=$overlay/gui-apps/nzlauncher-bin

mkdir -p "$overlay"/{metadata,profiles} "$package"
echo nzlauncher > "$overlay/profiles/repo_name"
printf 'masters = gentoo\nthin-manifests = true\nsign-manifests = false\n' > "$overlay/metadata/layout.conf"
cp "$here/nzlauncher-bin.ebuild" "$package/nzlauncher-bin-$pv.ebuild"
cd "$distfiles"
for file in "nzlauncher-bin-$pv"*; do
    echo "DIST $file $(stat -c %s "$file") BLAKE2B $(b2sum < "$file" | cut -d' ' -f1) SHA512 $(sha512sum < "$file" | cut -d' ' -f1)"
done > "$OLDPWD/Manifest.new"
cd - >/dev/null
sort -u Manifest.new > "$package/Manifest"
rm Manifest.new
