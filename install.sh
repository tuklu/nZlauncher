#!/usr/bin/env bash
set -euo pipefail

# nZlauncher installer
#   curl -fsSL https://tuklu.github.io/nZlauncher/install.sh | bash
#
# Adds the package repository of your distro (apt, dnf, zypper, apk, xbps) and
# installs from it, so updates come with the system's. Anywhere else it takes
# the prebuilt binaries, or builds from source.
#
# Overrides:
#   NZ_CHANNEL testing for release candidates (default: stable)
#   NZ_BINARY  set to 1 to skip the package manager
#   NZ_SITE    where the package repositories are
#   NZ_REPO    git url or local path to build from (default: github.com/tuklu/nZlauncher)
#   NZ_PREFIX  install dir without a package (default: /usr/local/bin)
#   NZ_BUILD   set to 1 to always build from source

REPO="${NZ_REPO:-https://github.com/tuklu/nZlauncher}"
RELEASE_URL="https://github.com/tuklu/nZlauncher/releases/latest/download"
SITE="${NZ_SITE:-https://tuklu.github.io/nZlauncher}"
CHANNEL="${NZ_CHANNEL:-stable}"

say()  { printf '\033[1m[nzlauncher]\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31m[nzlauncher]\033[0m %s\n' "$*" >&2; exit 1; }

root() { if [[ $EUID == 0 ]]; then "$@"; else sudo "$@"; fi; }
# has the site this file yet, so that a missing repository falls through
served() { curl -fsSIo /dev/null "$SITE/$1" 2>/dev/null; }
put() { root mkdir -p "$(dirname "$2")" && curl -fsSL "$SITE/$1" | root tee "$2" >/dev/null; }

unit="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/nzlauncher.service"

next_steps() {
    cat <<'EOF'

next steps:
  1. set a key that runs:   nzlauncher bar
     how, on your desktop:  https://github.com/tuklu/nZlauncher/blob/dev/docs/desktops.md
  2. pick what it does:     nzlauncher setup
  3. shorter to type:       alias nz=nzlauncher

EOF
}

start_daemon() {
    if [[ $EUID != 0 ]] && systemctl --user daemon-reload 2>/dev/null; then
        # restart: after an update the old one would keep answering
        if systemctl --user enable nzlauncher && systemctl --user restart nzlauncher; then
            say "the daemon runs, and starts when you log in"
        else
            say "the daemon did not start, see: systemctl --user status nzlauncher"
        fi
    else
        say "have your desktop start this when you log in: nzlauncher serve"
    fi
}

# ── package manager ───────────────────────────────────────────────────────────
# older releases don't have the libraries the GTK window needs
both() {
    root "$@" nzlauncher
    root "$@" nzlauncher-gtk || say "no GTK window here, only the terminal one"
}

no_package=3
install_package() {
    if [[ -e /run/ostree-booted ]]; then
        return "$no_package" # the system is read-only, /usr/local is not
    elif command -v apt-get >/dev/null && served "deb/dists/$CHANNEL/InRelease"; then
        put nzlauncher.gpg /etc/apt/keyrings/nzlauncher.gpg
        echo "deb [signed-by=/etc/apt/keyrings/nzlauncher.gpg] $SITE/deb $CHANNEL main" |
            root tee /etc/apt/sources.list.d/nzlauncher.list >/dev/null
        root apt-get update
        both apt-get install -y
    elif command -v dnf >/dev/null && served "rpm/$CHANNEL/nzlauncher.repo"; then
        put "rpm/$CHANNEL/nzlauncher.repo" /etc/yum.repos.d/nzlauncher.repo
        both dnf install -y
    elif command -v zypper >/dev/null && served "rpm/$CHANNEL/nzlauncher.repo"; then
        put "rpm/$CHANNEL/nzlauncher.repo" /etc/zypp/repos.d/nzlauncher.repo
        root zypper --non-interactive --gpg-auto-import-keys refresh nzlauncher
        both zypper --non-interactive install
    elif command -v apk >/dev/null && served "apk/$CHANNEL/$(uname -m)/APKINDEX.tar.gz"; then
        put nzlauncher.rsa.pub /etc/apk/keys/nzlauncher.rsa.pub
        root sed -i "\|^$SITE/apk/|d" /etc/apk/repositories
        echo "$SITE/apk/$CHANNEL" | root tee -a /etc/apk/repositories >/dev/null
        both apk add --no-cache
    elif command -v xbps-install >/dev/null && served "void/$CHANNEL/$(uname -m)-repodata"; then
        echo "repository=$SITE/void/$CHANNEL" | root tee /etc/xbps.d/nzlauncher.conf >/dev/null
        # it asks once whether to trust the key
        yes | root xbps-install -S >/dev/null || true
        both xbps-install -y
    else
        return "$no_package"
    fi
}

# set -e is off inside an if, so the result is looked at after
if [[ ${NZ_BUILD:-0} != 1 && ${NZ_BINARY:-0} != 1 ]]; then
    set +e
    (set -e; install_package)
    result=$?
    set -e
    if [[ $result == 0 ]]; then
        if [[ -e /usr/local/bin/nzlauncher ]]; then say "an older copy in /usr/local/bin hides this one, remove it"; fi
        # the service from an install without a package would win over the package's
        if grep -qs "^ExecStart=/usr/local/bin/nzlauncher" "$unit"; then mv "$unit" "$unit.old"; fi
        start_daemon
        next_steps
        exit 0
    fi
    if [[ $result != "$no_package" ]]; then
        fail "the package manager failed, see above. NZ_BINARY=1 installs without it"
    fi
    say "no package for this system, installing the binaries"
    if [[ $CHANNEL == testing ]]; then say "release candidates only come as packages, this is the stable version"; fi
fi

workdir=$(mktemp -d)
trap 'rm -rf "$workdir"' EXIT
binary=""

# ── prebuilt ──────────────────────────────────────────────────────────────────
# Two binaries: nzlauncher (static, no GTK) and nzlauncher-gtk (the GTK face).
case $(uname -m) in x86_64) arch=amd64 ;; aarch64) arch=arm64 ;; *) arch="" ;; esac
if [[ ${NZ_BUILD:-0} != 1 && -n $arch ]] && command -v curl >/dev/null; then
    say "trying prebuilt release"
    if curl -fsSL -o "$workdir/nzlauncher" "$RELEASE_URL/nzlauncher-linux-$arch" 2>/dev/null &&
       curl -fsSL -o "$workdir/nzlauncher-gtk" "$RELEASE_URL/nzlauncher-gtk-linux-$arch" 2>/dev/null &&
       curl -fsSL -o "$workdir/SHA256SUMS" "$RELEASE_URL/SHA256SUMS" 2>/dev/null; then
        for binary_name in nzlauncher nzlauncher-gtk; do
            want=$(awk -v f="$binary_name-linux-$arch" '$2 == f { print $1 }' "$workdir/SHA256SUMS")
            got=$(sha256sum "$workdir/$binary_name" | cut -d' ' -f1)
            [[ -n $want && $want == "$got" ]] || fail "$binary_name is not what the release has, try again"
        done
        chmod +x "$workdir/nzlauncher" "$workdir/nzlauncher-gtk"
        # the GTK face would open a window if run, so check its libraries instead
        if ldd "$workdir/nzlauncher-gtk" 2>/dev/null | grep -q 'not found'; then
            say "prebuilt GTK face is missing libraries here (gtk4, gtk4-layer-shell?), building from source"
        else
            binary=ok
            say "prebuilt binaries work"
        fi
    else
        say "no prebuilt available, building from source"
    fi
fi

# ── source build ──────────────────────────────────────────────────────────────
if [[ -z $binary ]]; then
    command -v go >/dev/null  || fail "go is required (pacman -S go | apt install golang)"
    command -v git >/dev/null || fail "git is required"
    command -v pkg-config >/dev/null || fail "pkg-config is required"
    pkg-config --exists gtk4 2>/dev/null ||
        fail "gtk4 dev files required (pacman -S gtk4 | apt install libgtk-4-dev)"
    pkg-config --exists gtk4-layer-shell-0 2>/dev/null ||
        fail "gtk4-layer-shell required (pacman -S gtk4-layer-shell | apt install libgtk4-layer-shell-dev)"

    say "fetching $REPO"
    git clone --depth 1 "$REPO" "$workdir/src" >/dev/null 2>&1 || fail "clone failed"

    say "building (first build compiles the GTK bindings, can take a few minutes)"
    (cd "$workdir/src" &&
        CGO_ENABLED=0 go build -ldflags "-s -w" -o "$workdir/nzlauncher" ./cmd/nzlauncher &&
        go build -ldflags "-s -w" -o "$workdir/nzlauncher-gtk" ./cmd/nzlauncher-gtk) 2>"$workdir/build.log" || {
        cat "$workdir/build.log" >&2
        fail "build failed"
    }
    binary=ok
fi

# ── install ───────────────────────────────────────────────────────────────────
prefix="${NZ_PREFIX:-/usr/local/bin}"

mkdir -p "$prefix" 2>/dev/null || true
if [[ -w $prefix ]]; then
    install -m755 "$workdir/nzlauncher" "$workdir/nzlauncher-gtk" "$prefix/"
else
    say "installing to $prefix needs sudo"
    sudo install -m755 "$workdir/nzlauncher" "$workdir/nzlauncher-gtk" "$prefix/"
fi

say "installed: $prefix/nzlauncher and $prefix/nzlauncher-gtk"
case ":$PATH:" in
*":$prefix:"*) ;;
*) say "note: $prefix is not in your PATH" ;;
esac

if command -v systemctl >/dev/null && [[ $EUID != 0 ]]; then
    mkdir -p "$(dirname "$unit")"
    cat > "$unit" <<EOF
[Unit]
Description=nZlauncher engine
PartOf=graphical-session.target
After=graphical-session.target

[Service]
ExecStart=$prefix/nzlauncher serve
Restart=on-failure
# an app opened from the desktop's search outlives a restart
KillMode=process

[Install]
WantedBy=graphical-session.target
EOF
fi
start_daemon
next_steps
