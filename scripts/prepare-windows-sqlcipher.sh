#!/usr/bin/env bash
# Run in Git Bash with the x64 MinGW toolchain selected for cgo.
set -euo pipefail
root=$(pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
manifest=./third_party/sqlcipher-upstream-sha256.json
url=$(node -p "require('$manifest').libtomcrypt.url")
digest=$(node -p "require('$manifest').libtomcrypt.sha256")
curl -fsSL --retry 3 "$url" -o "$work/source.tar.gz"
echo "$digest  $work/source.tar.gz" | sha256sum -c -
tar -xzf "$work/source.tar.gz" --strip-components=1 -C "$work"
dest="$root/third_party/libtomcrypt"
mkdir -p "$dest/src"
cd "$work"
if [[ -x /c/msys64/usr/bin/make.exe ]]; then
  export PATH="/c/msys64/usr/bin:$PATH"
fi
make -j4 CC=gcc libtomcrypt.a
cp -R src/headers "$dest/src/"
cp LICENSE libtomcrypt.a "$dest/"
