# Copyright 2026 tuklu
# Distributed under the terms of the MIT license

EAPI=8

inherit shell-completion systemd xdg

MY_PV=${PV/_/-}
URL="https://github.com/tuklu/nZlauncher"

DESCRIPTION="Launcher for Wayland that takes plain English and learns how you use it"
HOMEPAGE="${URL}"
SRC_URI="
	${URL}/archive/refs/tags/v${MY_PV}.tar.gz -> ${P}.tar.gz
	amd64? (
		${URL}/releases/download/v${MY_PV}/nzlauncher-linux-amd64 -> ${P}-amd64
		gtk? ( ${URL}/releases/download/v${MY_PV}/nzlauncher-gtk-linux-amd64 -> ${P}-gtk-amd64 )
	)
	arm64? (
		${URL}/releases/download/v${MY_PV}/nzlauncher-linux-arm64 -> ${P}-arm64
		gtk? ( ${URL}/releases/download/v${MY_PV}/nzlauncher-gtk-linux-arm64 -> ${P}-gtk-arm64 )
	)
"
S="${WORKDIR}/nZlauncher-${MY_PV}"

LICENSE="MIT"
SLOT="0"
KEYWORDS="-* ~amd64 ~arm64"
IUSE="+gtk"
RESTRICT="strip"

RDEPEND="
	gtk? (
		>=gui-libs/gtk-4.14:4[wayland]
		gui-libs/gtk4-layer-shell
		>=sys-libs/glibc-2.34
	)
"

QA_PREBUILT="usr/bin/*"

src_unpack() {
	unpack "${P}.tar.gz"
	cp "${DISTDIR}/${P}-${ARCH}" "${S}/nzlauncher.bin" || die
	chmod +x "${S}/nzlauncher.bin" || die
}

src_compile() {
	./nzlauncher.bin man > nzlauncher.1 || die
	./nzlauncher.bin completion zsh > _nzlauncher || die
	./nzlauncher.bin completion bash > nzlauncher || die
	./nzlauncher.bin completion fish > nzlauncher.fish || die
}

src_install() {
	doman nzlauncher.1
	dozshcomp _nzlauncher
	dobashcomp nzlauncher
	dofishcomp nzlauncher.fish
	newbin nzlauncher.bin nzlauncher
	insinto /usr
	doins -r packaging/desktop/share
	systemd_douserunit packaging/systemd/nzlauncher.service
	if use gtk; then
		newbin "${DISTDIR}/${P}-gtk-${ARCH}" nzlauncher-gtk
		insinto /etc/xdg/nzlauncher
		doins packaging/linux/config.toml
	fi
}

pkg_postinst() {
	xdg_pkg_postinst
	elog "Start the daemon when you log in: 'systemctl --user enable --now nzlauncher',"
	elog "or 'nzlauncher serve' from your desktop's autostart on OpenRC."
}
