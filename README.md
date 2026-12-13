# rahKit

Portable terminal toolkit for Ubuntu and Debian VPSs. Run `./rahkit` for the menu or `./rahkit help` for commands. Select the build for the machine running the tool. `uname -m` reports `x86_64` for amd64 and `aarch64` for arm64.

## First run

Copy the archive and checksum to a private directory on the VPS. For amd64, run the following there.

```sh
sha256sum -c rahKit-linux-amd64.tar.gz.sha256
tar -xzf rahKit-linux-amd64.tar.gz
cd rahKit
./rahkit add main
./rahkit start main
./rahkit doctor
```

Paste one share link at the hidden prompt. Use the same account and kit directory for all commands. For installation as root, extract in a root-owned directory and run the entire session as root. Never run a kit from an untrusted or shared writable directory.

- HTTP proxy at `127.0.0.1:10809`, SOCKS5 at `127.0.0.1:10808`. These listeners are available to other processes on the same host. Local listening status does not establish upstream reachability. `doctor` makes direct and proxied HTTPS requests to the services listed in its output.
- `./rahkit profiles` lists names. Run `./rahkit stop` and `./rahkit start backup` to switch. Xray runs in the background without enabling boot startup. Stop it before moving or replacing the kit.
- Supported inputs include common VLESS TCP, REALITY, WS, gRPC and XHTTP links, plain Shadowsocks without plugins, Trojan and base64 JSON VMess. Special provider extensions can require a custom outbound. `./rahkit add custom /path/to/outbound.json` accepts one trusted Xray proxy outbound or extracts the single outbound from a config. Custom inbounds, DNS, routing and additional outbounds are not imported.
- Profiles and the active configuration contain plaintext credentials in `state/` with private file permissions. Keep this directory and the diagnostic log private. Distribute the clean release archive only. Delete a stopped profile by removing its file in `state/profiles/`.
- If the upstream server is unreachable, use a different profile or the offline path. Xray must be able to resolve the upstream hostname if the profile uses one.

## Run programs and scripts

```sh
./rahkit run curl -fsSI https://github.com
./rahkit run bash ./install.sh
./rahkit run 'curl -fsSL https://example.org/setup.sh -o setup.sh && bash -n setup.sh'
./rahkit shell
```

The last command opens an interactive Bash session. Use `exit` to leave. A single argument to `run` is evaluated as Bash with pipefail. Several arguments run directly. Quote shell pipelines as a single string. Review downloaded scripts before execution.

Proxy environment variables apply to cooperating applications and their children. Programs that discard them, use custom DNS or start services may connect directly. No TUN, firewall modifications for proxying, ProxyChains or global proxy settings. Use `./rahkit pull` for image downloads. Docker daemon traffic and container networking are separate.

## Install Docker

```sh
./rahkit install proxy
# Or, on a connected server
./rahkit install direct
```

Uses distro APT packages for Docker and the available Compose package. Requires root, Bash, APT, dpkg, standard system tools, CA certificates and configured package sources. Ubuntu needs the universe component. APT shows planned changes. Installing Docker can start services and change host networking. Existing Docker installations are left alone in direct/proxy mode. No Docker daemon proxy setting is changed.

### Offline install

1. On the offline target, run `./rahkit install snapshot ./target`. Transfer the resulting folder to a trusted connected VPS with the same distro release, package sources and architecture. The snapshot contains the installed package inventory.
2. On the connected VPS run `./rahkit install prepare ./target` as root. This refreshes APT metadata and downloads packages against the target's dpkg status. Use a new snapshot folder for another attempt. Transfer `target/packages/` back.
3. On the target run `./rahkit install offline ./packages` as root, using the actual transferred directory. This checks package hashes and release identity before running APT with local package files and online sources disabled. Keep the target unchanged between steps. If dependencies are missing, refresh the snapshot and check source compatibility.

## Images across unreliable connections

```sh
# On the Iranian server while the proxy works
./rahkit pull nginx:alpine redis:7
./rahkit pull -f compose.yml

# On a connected machine, even without Docker
./rahkit fetch --direct --platform=linux/amd64 app.tar nginx:alpine redis:7

# Alternatively, export images already stored in the local Docker daemon
./rahkit export app.tar.gz nginx:alpine redis:7

# Optional upload if SSH works
./rahkit send app.tar user@iran-host

# On the receiving machine with Docker installed
./rahkit import app.tar
```

Choose the receiving architecture for `fetch`. It defaults to the current architecture. `fetch` and `pull` use the bundled crane registry client through Xray unless given `--direct`. `pull` uses temporary disk space for one image archive at a time and calls `docker image load`. `export` uses Docker save and gzip. Use tagged references and a fresh output filename. These workflows transfer images, excluding container state, volumes, environment files and secrets stored outside images. Loading may replace existing local tags.

Transfer **both** the archive and its adjacent `.sha256` file by any available route, including a laptop. Verify the checksum against a trusted copy if the channel is untrusted. Checksums detect corruption, they cannot authenticate someone who supplies both files. Use the same trust precautions for package bundles and releases.

`send` uses the system OpenSSH SFTP client in batch mode. It requires a known host and key-based login. It uploads to the remote login directory. Use a unique filename and retry the same command after interruption only if the remote partial file belongs to this archive. On the receiver pass the downloaded path to `import`. No SSH connection is needed for manual transfers.

For Compose, `-f compose.yml` uses `docker compose config --images` and requires Compose v2 on the machine resolving the file. Build-only services need to be built and tagged separately. Use `docker compose up -d --pull never` after loading all required images.

## Network tools

- `./rahkit dns` queries the built-in Iranian and public DNS candidates directly for three service domains. `./rahkit dns test 1.1.1.1 9.9.9.9` checks your own list. Results rank public IPv4 answers and average latency. Public addresses alone cannot establish that an answer is correct. Only test resolvers you are comfortable sending queries to.
- On systemd-resolved hosts use `resolvectl status` to review settings first. `./rahkit dns set eth0 1.1.1.1` sets runtime DNS for that interface. `./rahkit dns reset eth0` reverts **all** runtime overrides on that link. Substitute the actual interface. On other hosts use your network manager to apply the selected resolver.
- `./rahkit mirror` times direct HTTPS downloads of release and update metadata. `./rahkit mirror set https://archive.ubuntu.com/ubuntu` selects a compatible mirror for rahKit only. `./rahkit mirror reset` returns to normal system sources. APT verifies signed metadata during update. The official security repository remains in use and must also be reachable. Ranking does not guarantee package throughput.

## Build from source

On a connected build machine with Go 1.23+, Bash, file, curl, unzip, tar and shasum, run `go test ./...` and `./build.sh amd64 arm64`. Releases appear in `dist/`. The download script pins SHA-256 values for [Xray-core v26.11.9](https://github.com/XTLS/Xray-core/releases/tag/v26.11.9) and [crane v0.22.1](https://github.com/google/go-containerregistry/releases/tag/v0.22.1). License texts are bundled. Set `XRAY_TEST` to a native Xray binary when testing to run Xray's configuration validator. The Linux bundles do not require Go or downloads on first use.

The terminal menu takes inspiration from [XRayMesh](https://github.com/Erfan-XRay/XRayMesh). The network tools are local implementations inspired by [Paqet Tunnel Manager](https://github.com/behzadea12/Paqet-Tunnel-Manager), [IranDNSFinder](https://github.com/alinezamifar/IranDNSFinder) and [DetectUbuntuMirror](https://github.com/alinezamifar/DetectUbuntuMirror).
