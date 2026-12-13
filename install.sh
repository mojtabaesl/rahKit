#!/usr/bin/env bash
# Install the verified Linux release globally, online or from a local archive.
set -euo pipefail

fail() {
  printf 'RahKit: %s\n' "$*" >&2
  exit 1
}

privileged() {
  if [[ $EUID -ne 0 && $prefix == /usr/local ]]; then
    sudo "$@"
  else
    "$@"
  fi
}

managed_link() {
  local target dir
  target=$(readlink "$1") || return 1
  dir=$(dirname "$target")
  [[ $target == "$dir/rahkit" && $(dirname "$dir") == "$base" &&
     $(basename "$dir") =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ && -f $dir/.global ]]
}

main() {
  local version=v0.4.0 arch digest archive url tool base link dest legacy
  prefix="${RAHKIT_PREFIX:-/usr/local}"
  [[ $prefix == /* ]] || fail "RAHKIT_PREFIX must be an absolute path."
  [[ $(uname -s) == Linux ]] || fail "Run this installer on the Linux VPS."
  case "$(uname -m)" in
    x86_64|amd64)
      arch=amd64
      digest=3db35c8dcc2a17a3b570f7b964d3ad6e28dd7bf00192cd11d4b90b87c51b2ab3
      ;;
    aarch64|arm64)
      arch=arm64
      digest=3288cf14c45918695c3404c653d576c807502c136ceb9214ec6b43d48c4a0b09
      ;;
    *) fail "Unsupported CPU. This release supports amd64 and arm64." ;;
  esac

  base="$prefix/lib/rahKit"
  dest="$base/$version"
  link="$prefix/bin/rahkit"
  if [[ -L $link ]]; then
    managed_link "$link" || fail "Refusing to replace unrelated symlink $link."
  elif [[ -e $link ]]; then
    fail "Refusing to replace $link."
  fi
  if [[ -L $dest || ( -e $dest && ! -f $dest/.global ) ]]; then
    fail "Unmanaged installation at $dest. Nothing changed."
  fi
  if [[ $EUID -ne 0 && $prefix == /usr/local ]]; then
    command -v sudo >/dev/null || fail "Run this installer as root or install sudo."
    sudo -v
  fi
  for tool in sha256sum tar gzip mktemp install ln; do
    command -v "$tool" >/dev/null || fail "Missing required command $tool."
  done

  work=$(mktemp -d)
  trap 'rm -rf -- "$work"' EXIT
  archive="rahKit-linux-$arch.tar.gz"
  if [[ $# -eq 1 ]]; then
    cp -- "$1" "$work/$archive"
  elif [[ $# -eq 0 ]]; then
    url="https://github.com/mojtabaesl/rahKit/releases/download/$version/$archive"
    printf 'Downloading RahKit %s for Linux %s…\n' "$version" "$arch"
    curl -fLsS --proto '=https' --proto-redir '=https' --retry 2 --connect-timeout 15 \
      -o "$work/$archive" "$url" ||
      fail "Download failed. See the README for manual transfer."
  else
    fail "Usage: bash install.sh [bundle.tar.gz]"
  fi
  (cd "$work" && printf '%s  %s\n' "$digest" "$archive" | sha256sum -c -) ||
    fail "Checksum verification failed. Nothing installed."
  tar -xzf "$work/$archive" --no-same-owner -C "$work"
  cd "$work/rahKit"
  for tool in rahkit bin/xray bin/crane docker.sh README.md licenses/crane.txt licenses/Xray.txt; do
    [[ -f $tool ]] || fail "Missing file $tool."
  done

  # Keep the system files separate from each account's private state.
  umask 022
  privileged mkdir -p "$prefix/bin" "$base"
  if [[ ! -e $dest ]]; then
    stage=$(privileged mktemp -d "$base/.install.XXXXXXXX")
    trap 'rm -rf -- "$work"; privileged rm -rf -- "$stage"' EXIT
    privileged install -d -m 755 "$stage/$version/bin" "$stage/$version/licenses"
    privileged install -m 755 rahkit "$stage/$version/"
    privileged install -m 755 bin/xray bin/crane "$stage/$version/bin/"
    privileged install -m 644 docker.sh README.md "$stage/$version/"
    privileged install -m 644 licenses/*.txt "$stage/$version/licenses/"
    privileged touch "$stage/$version/.global"
    privileged mv -n "$stage/$version" "$base/"
  fi
  [[ -x $dest/rahkit && -f $dest/.global ]] || fail "Incomplete installation at $dest."
  cd /
  privileged ln -sfn "$dest/rahkit" "$link"
  # Retire only a managed mixed-case command after the new one is in place.
  legacy="$prefix/bin/rahKit"
  if [[ -L $legacy ]] && managed_link "$legacy" && [[ $(readlink "$legacy") != "$dest/rahkit" ]]; then
    privileged unlink "$legacy"
  fi
  printf 'Installed RahKit %s at %s\n' "$version" "$link"
  if [[ :$PATH: == *:"$prefix/bin":* ]]; then
    printf 'Open the menu with  rahkit\n'
  else
    printf 'Add %s/bin to PATH or run %s\n' "$prefix" "$link"
  fi
}

main "$@"
