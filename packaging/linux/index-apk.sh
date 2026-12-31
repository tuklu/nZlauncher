#!/bin/sh
set -eu

apk add -q --no-progress abuild
for arch in x86_64 aarch64; do
    ls /packages/*_"$arch".apk >/dev/null 2>&1 || continue
    mkdir -p "/site/apk/$CHANNEL/$arch"
    cd "/site/apk/$CHANNEL/$arch"
    # apk looks for <name>-<version>.apk
    for package in /packages/*_"$arch".apk; do
        cp "$package" "$(tar -xzOf "$package" .PKGINFO 2>/dev/null |
            awk -F' = ' '/^pkgname/ { n = $2 } /^pkgver/ { v = $2 } END { print n "-" v }').apk"
    done
    # the signed index holds the checksum of every package, so they need no
    # signature of their own
    apk index -q --allow-untrusted -o APKINDEX.tar.gz ./*.apk
    abuild-sign -q -k /keys/nzlauncher.rsa -p nzlauncher.rsa.pub APKINDEX.tar.gz
done
chown -R "$OWNER" "/site/apk"
