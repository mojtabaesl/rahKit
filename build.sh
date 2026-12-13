#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
export GOCACHE="$PWD/.cache/go" CGO_ENABLED=0
export COPYFILE_DISABLE=1
mkdir -p dist
for arch in "${@:-amd64}"; do
  bash fetch.sh "$arch"
  case $arch in
    amd64) x=64; c=x86_64 ;;
    arm64) x=arm64-v8a; c=arm64 ;;
    *) exit 2 ;;
  esac
  work="$(mktemp -d "$PWD/.cache/build-XXXXXX")"
  d="$work/rahKit"
  mkdir -p "$d/bin" "$d/licenses"
  GOOS=linux GOARCH="$arch" go build -trimpath -ldflags='-s -w' -o "$d/rahkit" .
  unzip -p ".cache/Xray-linux-$x.zip" xray > "$d/bin/xray"
  unzip -p ".cache/Xray-linux-$x.zip" LICENSE > "$d/licenses/Xray.txt"
  tar -xOzf ".cache/go-containerregistry_Linux_$c.tar.gz" crane > "$d/bin/crane"
  tar -xOzf ".cache/go-containerregistry_Linux_$c.tar.gz" LICENSE > "$d/licenses/crane.txt"
  GOOS=linux GOARCH="$arch" go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' . | sort -u |
    while read -r module dir; do
      [[ -n "$module" ]] || continue
      printf '\n%s\n\n' "$module"
      if [[ -f "$dir/LICENSE" ]]; then cat "$dir/LICENSE"; else cat "$dir/LICENSE.txt"; fi
    done > "$d/licenses/ui.txt"
  chmod 755 "$d/bin/"*
  cp docker.sh README.md "$d/"
  touch "$d/.portable"
  for f in "$d"/bin/* "$d/rahkit"; do
    file "$f" | grep 'ELF 64-bit'
  done
  name="rahKit-linux-$arch.tar.gz"
  # USTAR keeps Linux releases free of macOS extended attributes and PAX headers.
  tar --format=ustar -czf "$work/$name" -C "$work" rahKit
  mv "$work/$name" dist/
  (cd dist && shasum -a 256 "$name" > "$name.sha256")
done
