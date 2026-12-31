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
# GTK takes an hour to build, finding everything it needs is enough
eselect profile set default/linux/amd64/23.0/desktop
emerge -p --quiet nzlauncher-bin | grep -E "gtk|nzlauncher"
IN
)
docker run --rm --volumes-from portage -v "$overlay:/var/db/repos/nzlauncher" \
    -v "$distfiles:/distfiles:ro" gentoo/stage3 bash -euo pipefail -c "$script"
