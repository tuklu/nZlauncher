#!/usr/bin/env bash
set -euo pipefail

# Installs from a package site in a clean container, the way a user would, and
# asks the result something:
#   packaging/linux/test.sh <image> <site folder> <channel> [cli]
# With cli the GTK window is expected to be missing: its libraries are too old.
image=$1 site=$(realpath "$2") channel=$3 kind=${4:-gtk}
here=$(realpath "$(dirname "$0")/../..")

script=$(cat <<'IN'
{
    if command -v apt-get; then
        apt-get update -qq && apt-get install -qqy curl ca-certificates python3 man-db
        rm -f /etc/dpkg/dpkg.cfg.d/excludes /etc/dpkg/dpkg.cfg.d/docker*
    elif command -v dnf; then dnf install -qy --allowerasing curl python3
    elif command -v zypper; then zypper -nq install curl python3 gawk
    elif command -v apk; then apk add -q bash curl python3
    elif command -v xbps-install; then xbps-install -Suy xbps && xbps-install -y bash curl python3
        rm -f /etc/xbps.d/noextract.conf # the image leaves out completions
    fi
} >/tmp/setup.log 2>&1 || { cat /tmp/setup.log; exit 1; }
(cd /site && exec python3 -m http.server 8765 >/dev/null 2>&1) &
sleep 1

NZ_SITE=http://localhost:8765 NZ_CHANNEL=$CHANNEL bash /install.sh >/tmp/install.log 2>&1 || { tail -40 /tmp/install.log; exit 1; }
! grep -q "no package for this system" /tmp/install.log || { tail -40 /tmp/install.log; exit 1; }

nzlauncher --version
nzlauncher query "5 km to miles" | grep -q "3.10686" || { echo "wrong answer"; exit 1; }
nzlauncher man | grep -q nzlauncher
test -e /usr/share/bash-completion/completions/nzlauncher
test -e /usr/share/krunner/dbusplugins/nzlauncher.desktop
if [ "$KIND" = cli ]; then
    ! command -v nzlauncher-gtk || { echo "GTK window installed, expected none"; exit 1; }
else
    command -v nzlauncher-gtk || { echo "no GTK window installed"; tail -40 /tmp/install.log; exit 1; }
    ! ldd /usr/bin/nzlauncher-gtk 2>&1 | grep "not found\|Error" || exit 1
    grep -q gtk /etc/xdg/nzlauncher/config.toml
fi
echo "ok, $KIND"
IN
)
docker run --rm -e CHANNEL="$channel" -e KIND="$kind" \
    -v "$site:/site:ro" -v "$here/install.sh:/install.sh:ro" "$image" sh -euc "$script"
