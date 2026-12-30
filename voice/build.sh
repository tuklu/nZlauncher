#!/usr/bin/env bash
set -euo pipefail

# Builds nzlauncher-voice into voice/target/release. The tinyasr repository
# holds gigabytes of models, so only its sources are fetched, at one commit.
commit=c2e03f26442ab2e4b9e14c3919a85eede2f86d84

cd "$(dirname "$0")"
if [[ $(git -C tinyasr rev-parse HEAD 2>/dev/null) != "$commit" || ! -f tinyasr/Cargo.toml ]]; then
    rm -rf tinyasr
    git init -q tinyasr
    git -C tinyasr remote add origin https://github.com/dkaraush/tinyasr
    git -C tinyasr sparse-checkout set --no-cone /src/ /Cargo.toml /LICENSE
    git -C tinyasr fetch -q --depth 1 --filter=blob:none origin "$commit"
    git -C tinyasr checkout -q "$commit"
fi
cargo build --release --locked
