#!/usr/bin/env bash
set -euo pipefail

# Installs from an overlay in a Gentoo container: test.sh <overlay> <distfiles>
overlay=$(realpath "$1") distfiles=$(realpath "$2")
docker create -v /var/db/repos/gentoo --name portage gentoo/portage >/dev/null
trap 'docker rm -v portage >/dev/null' EXIT
script=$(cat <<'IN'
mkdir -p /etc/portage/repos.conf
printf '[nzlauncher]\nlocation = /var/db/repos/nzlauncher\n' > /etc/portage/repos.conf/nzlauncher.conf
cp /distfiles/* /var/cache/distfiles/
export ACCEPT_KEYWORDS="~amd64" FEATURES="-ipc-sandbox -network-sandbox -pid-sandbox -sandbox -usersandbox"
USE=-gtk emerge -q nzlauncher-bin
nzlauncher --version
nzlauncher query "5 km to miles" | grep "3.10686"
test -e /usr/lib/systemd/user/nzlauncher.service
# GTK takes an hour to build: its packages have to exist, and the window's
# files have to install
for atom in ">=gui-libs/gtk-4.14:4" gui-libs/gtk4-layer-shell; do
    portageq best_visible / "$atom" | grep .
done
USE=gtk emerge -q --nodeps nzlauncher-bin
test -x /usr/bin/nzlauncher-gtk
grep gtk /etc/xdg/nzlauncher/config.toml
IN
)
docker run --rm --volumes-from portage -v "$overlay:/var/db/repos/nzlauncher" \
    -v "$distfiles:/distfiles:ro" gentoo/stage3 bash -euo pipefail -c "$script"
