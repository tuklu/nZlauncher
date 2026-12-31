# Install

This works on any distro. It adds the package repository for yours, installs
from it and starts the daemon:

```sh
curl -fsSL https://tuklu.github.io/nZlauncher/install.sh | bash
```

Updates then come with the rest of your system. To do it by hand, use the
commands below.

There are two packages: `nzlauncher` is the launcher, `nzlauncher-gtk` its
window. After installing, [set a key](desktops.md#set-a-key).

## Debian, Ubuntu, Mint, Pop!_OS

```sh
sudo install -d /etc/apt/keyrings
sudo curl -fsSLo /etc/apt/keyrings/nzlauncher.gpg https://tuklu.github.io/nZlauncher/nzlauncher.gpg
echo "deb [signed-by=/etc/apt/keyrings/nzlauncher.gpg] https://tuklu.github.io/nZlauncher/deb stable main" | sudo tee /etc/apt/sources.list.d/nzlauncher.list
sudo apt update
sudo apt install nzlauncher nzlauncher-gtk
```

## Fedora

```sh
sudo curl -fsSLo /etc/yum.repos.d/nzlauncher.repo https://tuklu.github.io/nZlauncher/rpm/stable/nzlauncher.repo
sudo dnf install nzlauncher nzlauncher-gtk
```

RHEL, AlmaLinux and Rocky are the same, without `nzlauncher-gtk`.

## openSUSE Tumbleweed

```sh
sudo zypper addrepo https://tuklu.github.io/nZlauncher/rpm/stable/nzlauncher.repo
sudo zypper install nzlauncher nzlauncher-gtk
```

## Arch

```sh
paru -S nzlauncher-bin
```

`nzlauncher-git` in [packaging/arch](../packaging/arch) builds the newest
source.

## Alpine

```sh
sudo wget -O /etc/apk/keys/nzlauncher.rsa.pub https://tuklu.github.io/nZlauncher/nzlauncher.rsa.pub
echo https://tuklu.github.io/nZlauncher/apk/stable | sudo tee -a /etc/apk/repositories
sudo apk add nzlauncher nzlauncher-gtk
```

The window needs Alpine's community repository, which is on after a normal
install.

## Void

```sh
echo repository=https://tuklu.github.io/nZlauncher/void/stable | sudo tee /etc/xbps.d/nzlauncher.conf
sudo xbps-install -S nzlauncher nzlauncher-gtk
```

## Gentoo

```sh
sudo tee /etc/portage/repos.conf/nzlauncher.conf <<'EOF'
[nzlauncher]
location = /var/db/repos/nzlauncher
sync-type = git
sync-uri = https://github.com/tuklu/nZlauncher.git
sync-git-clone-extra-opts = --branch gentoo
EOF
sudo emaint sync -r nzlauncher
echo gui-apps/nzlauncher-bin | sudo tee -a /etc/portage/package.accept_keywords/nzlauncher
sudo emerge gui-apps/nzlauncher-bin
```

## NixOS and Nix

```sh
nix run github:tuklu/nZlauncher -- setup show     # try it
nix profile install github:tuklu/nZlauncher       # keep it
```

This needs flakes turned on. In a NixOS config, use
`inputs.nzlauncher.packages.${system}.default`.

## Anything else

The installer falls back to the plain binaries in `/usr/local/bin`. They need
glibc 2.34 and, for the window, gtk4 4.14 and gtk4-layer-shell. That is also
the way on Silverblue and other read-only systems.

## Which systems get the window

| | Terminal version | GTK window |
|---|---|---|
| Debian 13, Ubuntu 25.04 and newer | yes | yes |
| Fedora, openSUSE Tumbleweed, Arch, Alpine, Void, Gentoo, NixOS | yes | yes |
| Debian 12, Ubuntu 24.04, RHEL 9 and 10 | yes | no, their libraries are too old |

The terminal version opens in ghostty, so without the window you need that
installed. Packages are for x86_64 and arm64.

## Start the daemon

The installer does this. By hand, on a distro with systemd:

```sh
systemctl --user enable --now nzlauncher
```

On Alpine and Void the package adds it to the desktop's autostart. Window
managers don't read that, so there add `nzlauncher serve` to the config
yourself.

## Release candidates

To test the next version, put `testing` where the commands above say `stable`,
or:

```sh
curl -fsSL https://tuklu.github.io/nZlauncher/install.sh | NZ_CHANNEL=testing bash
```

## Remove it

Remove the packages the way you installed them, then the repository file you
added. Your settings are in `~/.config/nzlauncher` and what it learned is in
`~/.local/share/nzlauncher`.
