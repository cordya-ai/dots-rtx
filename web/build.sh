#!/bin/bash
# Builds the Windows program and the page that offers it.
set -euo pipefail
cd "$(dirname "$0")/.."
want=1.27.5
if ! command -v go > /dev/null || [ "$(go env GOVERSION)" != "go$want" ]; then
  case $(uname -m) in aarch64) arch=arm64 ;; *) arch=amd64 ;; esac
  d=$(mktemp -d)
  curl -fsSL "https://go.dev/dl/go$want.linux-$arch.tar.gz" | tar -xz -C "$d"
  export PATH="$d/go/bin:$PATH"
fi
out=web/public
mkdir -p "$out"
GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o "$out/dots-rtx.exe" .
version=$(sed -n 's/^var version = "\(.*\)"$/\1/p' main.go)
sum=$(sha256sum "$out/dots-rtx.exe" | cut -d' ' -f1)
size=$(( ($(wc -c < "$out/dots-rtx.exe") + 524288) / 1048576 ))
sed -e "s/@VERSION@/$version/g" -e "s/@SHA256@/$sum/g" -e "s/@SIZE@/$size/g" web/index.html > "$out/index.html"
echo "Dots RTX $version, $size MB, sha256 $sum"
