#!/usr/bin/env bash
# Install the portable Linux bundle under the current account.
set -euo pipefail
umask 077

fail() {
  printf 'rahKit: %s\n' "$*" >&2
  exit 1
}

main() {
  local version=v0.1.0 arch digest archive url dest tool
  [[ $(uname -s) == Linux ]] || fail "Run this installer on the Linux VPS."
  case "$(uname -m)" in
    x86_64|amd64)
      arch=amd64
      digest=b6d1705e7a9a54fdf2dd7951663fb04b27e7b7abc8cc62291f79a950afb9769d
      ;;
    aarch64|arm64)
      arch=arm64
      digest=e1083074bfcc2fbead9010e6f922a26dea828bd1710a18c45faea6c5cd4a9223
      ;;
    *) fail "Unsupported CPU. This release supports amd64 and arm64." ;;
  esac

  dest="${HOME:?Set HOME to your private home directory}/rahKit"
  [[ ! -e "$dest" && ! -L "$dest" ]] ||
    fail "$dest already exists. Nothing changed. Run $dest/rahkit if already installed."
  for tool in curl sha256sum tar gzip mktemp mv; do
    command -v "$tool" >/dev/null || fail "Missing $tool. See the manual transfer instructions in the README."
  done

  work=$(mktemp -d "$HOME/.rahkit-install.XXXXXXXX")
  trap 'rm -rf -- "$work"' EXIT
  archive="rahKit-linux-$arch.tar.gz"
  url="https://github.com/mojtabaesl/rahKit/releases/download/$version/$archive"
  printf 'Downloading rahKit %s for Linux %s…\n' "$version" "$arch"
  curl -fLsS --proto '=https' --proto-redir '=https' --retry 2 --connect-timeout 15 \
    -o "$work/$archive" "$url" ||
    fail "Download failed. Use the manual transfer instructions in the README."
  (cd "$work" && printf '%s  %s\n' "$digest" "$archive" | sha256sum -c -) ||
    fail "Checksum verification failed. Nothing installed."

  tar -xzf "$work/$archive" --no-same-owner -C "$work"
  for tool in rahkit bin/xray bin/crane; do
    [[ -x "$work/rahKit/$tool" ]] || fail "Incomplete bundle. Missing executable $tool."
  done
  [[ -f "$work/rahKit/docker.sh" ]] || fail "Missing Docker installer."
  mv -n "$work/rahKit" "$HOME/"
  [[ ! -d "$work/rahKit" ]] || fail "$dest already exists. Nothing changed."
  printf 'Installed in %s\nOpen the menu with  ~/rahKit/rahkit\n' "$dest"
}

# Keep the call last so a truncated download cannot start an installation.
main
