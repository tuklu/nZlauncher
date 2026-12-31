#!/bin/sh
set -eu

apt-get update -qq
apt-get install -qqy --no-install-recommends apt-utils createrepo-c rpm gpg gpg-agent openssl >/dev/null 2>&1
gpg --batch -q --import /keys/gpg
cd /site
gpg --export > nzlauncher.gpg
gpg --armor --export > nzlauncher.asc
openssl rsa -in /keys/nzlauncher.rsa -pubout -out nzlauncher.rsa.pub 2>/dev/null

mkdir -p "deb/pool/$CHANNEL" "rpm/$CHANNEL"
cp /packages/*.deb "deb/pool/$CHANNEL/"
cp /packages/*.rpm "rpm/$CHANNEL/"

cd deb
for arch in amd64 arm64; do
    dir=dists/$CHANNEL/main/binary-$arch
    mkdir -p "$dir"
    apt-ftparchive --arch "$arch" packages "pool/$CHANNEL" > "$dir/Packages"
    gzip -9kn "$dir/Packages"
done
apt-ftparchive -o APT::FTPArchive::Release::Origin=nZlauncher \
    -o APT::FTPArchive::Release::Suite="$CHANNEL" -o APT::FTPArchive::Release::Codename="$CHANNEL" \
    -o APT::FTPArchive::Release::Components=main -o APT::FTPArchive::Release::Architectures="amd64 arm64" \
    release "dists/$CHANNEL" > /tmp/Release
gpg --batch --clearsign -o "dists/$CHANNEL/InRelease" /tmp/Release

cd "/site/rpm/$CHANNEL"
rpmsign --define "_gpg_name $(gpg --list-keys --with-colons | awk -F: '/^fpr/ { print $10; exit }')" --addsign ./*.rpm >/dev/null
createrepo_c -q --compress-type gz .
gpg --batch --detach-sign --armor repodata/repomd.xml
cat > nzlauncher.repo <<REPO
[nzlauncher]
name=nZlauncher
baseurl=$URL/rpm/$CHANNEL
gpgkey=$URL/nzlauncher.asc
gpgcheck=1
repo_gpgcheck=1
enabled=1
REPO
chown -R "$OWNER" /site
