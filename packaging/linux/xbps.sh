#!/bin/sh
set -eu

# Runs in a Void container, package.sh calls it: <version> <arch> <owner>
version=$(echo "$1" | tr -d -)
case $2 in amd64) arch=x86_64 ;; arm64) arch=aarch64 ;; esac
cd /src

cli=/tmp/cli gtk=/tmp/gtk
install -Dm755 stage/nzlauncher $cli/usr/bin/nzlauncher
install -Dm644 stage/nzlauncher.1.gz $cli/usr/share/man/man1/nzlauncher.1.gz
install -Dm644 stage/_nzlauncher $cli/usr/share/zsh/site-functions/_nzlauncher
install -Dm644 stage/nzlauncher.bash $cli/usr/share/bash-completion/completions/nzlauncher
install -Dm644 stage/nzlauncher.fish $cli/usr/share/fish/vendor_completions.d/nzlauncher.fish
cp -r packaging/desktop/share $cli/usr/
install -Dm644 LICENSE $cli/usr/share/licenses/nzlauncher/LICENSE
install -Dm644 packaging/linux/autostart.desktop $cli/etc/xdg/autostart/nzlauncher.desktop
install -Dm755 stage/nzlauncher-gtk $gtk/usr/bin/nzlauncher-gtk
install -Dm644 packaging/linux/config.toml $gtk/etc/xdg/nzlauncher/config.toml

cd /out
common="-A $arch -H https://github.com/tuklu/nZlauncher -l MIT"
xbps-create $common -n "nzlauncher-${version}_1" -m "tuklu <ssh@tuklu.dev>" \
    -s "Launcher for Wayland that takes plain English" $cli
xbps-create $common -n "nzlauncher-gtk-${version}_1" -m "tuklu <ssh@tuklu.dev>" \
    -s "GTK window for nZlauncher" -F "/etc/xdg/nzlauncher/config.toml" \
    -D "nzlauncher>=0 gtk4>=4.14 gtk4-layer-shell>=1.0" $gtk
chown "$3" ./*.xbps
