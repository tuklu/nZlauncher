#!/usr/bin/env bash
set -euo pipefail

# Makes the two signing keys of the package site: keys.sh <folder>
# gpg is for apt, dnf and zypper, rsa for apk and xbps.
out=$1
mkdir -p -m700 "$out"
[[ ! -e $out/gpg && ! -e $out/rsa ]] || { echo "$out already holds keys" >&2; exit 1; }
umask 077
GNUPGHOME=$(mktemp -d)
export GNUPGHOME
trap 'gpgconf --kill all; rm -rf "$GNUPGHOME"' EXIT
gpg --batch -q --passphrase '' --quick-gen-key 'nZlauncher packages' rsa4096 sign never
gpg --armor --export-secret-keys > "$out/gpg"
openssl genrsa -traditional -out "$out/rsa" 4096 2>/dev/null
