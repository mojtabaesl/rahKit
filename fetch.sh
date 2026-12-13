#!/usr/bin/env bash
# Build host only. Pinned upstream release asset SHA-256 values.
set -eu
cd "$(dirname "$0")"
mkdir -p .cache
fetch() {
  local sum="$1" url="$2" file=".cache/${2##*/}"
  if [[ ! -s "$file" ]]; then
    curl -fsSL --retry 3 --connect-timeout 20 --max-time 480 "$url" -o "$file.part"
    printf '%s  %s\n' "$sum" "$file.part" | shasum -a 256 -c -
    mv "$file.part" "$file"
  fi
  printf '%s  %s\n' "$sum" "$file" | shasum -a 256 -c -
}
x=https://github.com/XTLS/Xray-core/releases/download/v26.11.9/Xray
c=https://github.com/google/go-containerregistry/releases/download/v0.22.1/go-containerregistry
case "$1" in
  amd64)
    fetch b651f7e1d9966ee2c1b1ee1bf8b52c72771824d3065dce96bbc8bcc19ed95f82 "$x-linux-64.zip"
    fetch 0ab7a1d6932a213aed964ce97666c3077fe691c8606413674a8b3e0b9ec4cda0 "${c}_Linux_x86_64.tar.gz" ;;
  arm64)
    fetch 64ed6858982a7f5eb85d88b811089063bd4f17561f4c8f44e0f1dc8e6f6430be "$x-linux-arm64-v8a.zip"
    fetch 898c0cff975f898a33e8c4580bdafb0e7c02c7faa33374e946762f97c4ab7110 "${c}_Linux_arm64.tar.gz" ;;
  mac-test)
    fetch 233f0c66681cd0726f81a6b2b6ed6a5710869e312047b522e46ed53035bebd26 "$x-macos-arm64-v8a.zip"
    fetch 2231fc8df8806d20d680ff1225db44e095a55dd6ac1ae8eced4faf4b278b78fb "${c}_Darwin_arm64.tar.gz" ;;
  *) exit 2 ;;
esac
