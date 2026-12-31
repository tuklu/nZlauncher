#!/bin/sh
set -eu

mkdir -p "/site/void/$CHANNEL"
cd "/site/void/$CHANNEL"
cp /packages/*.xbps .
for arch in x86_64 aarch64; do
    ls ./*."$arch".xbps >/dev/null 2>&1 || continue
    export XBPS_TARGET_ARCH=$arch
    xbps-rindex -a ./*."$arch".xbps
    xbps-rindex --privkey /keys/nzlauncher.rsa --signedby nZlauncher --sign .
    xbps-rindex --privkey /keys/nzlauncher.rsa --sign-pkg ./*."$arch".xbps
done
chown -R "$OWNER" /site/void
