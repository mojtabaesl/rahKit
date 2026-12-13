#!/usr/bin/env bash
# Called by rahkit. Use distro packages and signed APT repositories.
set -euo pipefail
umask 022
state_dir="${1:?Missing rahKit state directory}"
shift
. /etc/os-release
case "$ID" in ubuntu|debian) ;; *) echo "Ubuntu or Debian required" >&2; exit 1 ;; esac
target="$ID-$VERSION_CODENAME-$(dpkg --print-architecture)"
mode="${1:-}"
dir="${2:-}"
if [[ $mode == snapshot ]]; then
    umask 077
    mkdir -- "$dir"
    cp /var/lib/dpkg/status "$dir/status"
    printf '%s\n' "$target" > "$dir/target"
    echo "Copy $dir to a connected $target machine. It contains your installed package list."
    exit 0
fi
if [[ $EUID -ne 0 ]]; then echo "Run the Docker installer as root" >&2; exit 1; fi
opts=()
install_opts=(--no-install-recommends --no-remove)
case "$mode" in
  proxy)
    opts+=(-o Acquire::http::Proxy=http://127.0.0.1:10809 -o Acquire::https::Proxy=http://127.0.0.1:10809) ;;
  direct|prepare) ;;
  offline)
    cd -- "$dir"
    [[ $(cat target) == "$target" ]] || { echo "Target release/architecture mismatch" >&2; exit 1; }
    sha256sum --strict -c SHA256SUMS
    debs=()
    while read -r hash file; do
      [[ "$file" == target ]] && continue
      [[ "$file" =~ ^[[:alnum:]][[:alnum:].+_%~-]*\.deb$ && ! -L "$file" ]] || exit 1
      debs+=("./$file")
    done < SHA256SUMS
    (("${#debs[@]}")) || exit 1
    # Ignore online sources and package lists. Only local archives are candidates.
    apt-get "${install_opts[@]}" -o Dir::Etc::sourcelist=/dev/null -o Dir::Etc::sourceparts=- install "${debs[@]}"
    docker --version
    exit 0 ;;
  *) exit 2 ;;
esac
if [[ -f "$state_dir/mirror.list" ]]; then
    opts+=(-o "Dir::Etc::sourcelist=$state_dir/mirror.list" -o Dir::Etc::sourceparts=- -o APT::Get::List-Cleanup=false)
fi
if [[ $mode == prepare ]]; then
    dir="$(cd -- "$dir" && pwd)"
    [[ -s "$dir/status" && $(cat "$dir/target") == "$target" ]] || { echo "Use a snapshot matching $target" >&2; exit 1; }
    mkdir "$dir/packages"
    cp "$dir/target" "$dir/packages/"
    opts+=(-o "Dir::State::status=$dir/status" -o "Dir::Cache::archives=$dir/packages/")
elif command -v docker >/dev/null; then
    echo "Docker is already present. Leaving it unchanged."
    exit 0
fi
apt-get "${opts[@]}" -o APT::Update::Error-Mode=any update
pkgs=(docker.io iptables)
if apt-cache "${opts[@]}" show docker-cli >/dev/null 2>&1; then
    pkgs+=(docker-cli)
fi
for plugin in docker-compose-v2 docker-compose; do
    if apt-cache "${opts[@]}" show "$plugin" >/dev/null 2>&1; then
        pkgs+=("$plugin")
        break
    fi
done
if [[ $mode == prepare ]]; then
    apt-get "${opts[@]}" "${install_opts[@]}" --download-only -y install "${pkgs[@]}"
    cd "$dir/packages"
    sha256sum target *.deb > SHA256SUMS
    echo "Copy $dir/packages back to the target, then run rahkit install offline PATH"
else
    apt-get "${opts[@]}" "${install_opts[@]}" install "${pkgs[@]}"
    docker --version
fi
