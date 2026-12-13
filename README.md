# rahKit

Run commands through Xray, install Docker, and move images between Linux servers when international connectivity is unreliable.

**Ubuntu & Debian** · **AMD64 & ARM64** · [Download v0.1.0](https://github.com/mojtabaesl/rahKit/releases/tag/v0.1.0) · [Troubleshooting](#troubleshooting)

Each bundle includes rahKit, Xray and the crane registry client. You can start the proxy without installing packages, running APT or compiling Go.

| What can your VPS reach? | Start here |
| --- | --- |
| GitHub and release downloads | [Install with one command](#install-with-one-command) |
| Your laptop or another server, but GitHub is blocked | [Transfer rahKit manually](#transfer-rahkit-manually) |
| An Xray server, but package or image downloads fail | [Start the proxy](#start-the-proxy) → [Install Docker](#install-docker) → [Pull images](#pull-images) |
| No working international route, even through Xray | [Prepare Docker packages offline](#install-docker-offline) or [transfer images](#transfer-docker-images) |

## Install with one command

Use the same account for setup and daily use. A regular user can run the proxy. To install Docker as well, start a root login shell (`sudo -i`) before installing rahKit. Keep root’s copy in a root-owned directory.

On the **VPS**, run this in Bash. You need `curl`, `tar`, `gzip` and `sha256sum`.

```bash
curl -fsSL https://raw.githubusercontent.com/mojtabaesl/rahKit/v0.1.0/install.sh | bash
```

The [installer](https://github.com/mojtabaesl/rahKit/blob/v0.1.0/install.sh) detects the CPU, checks the download against a pinned SHA-256 digest and installs into `~/rahKit`. It leaves existing folders untouched. It does not install Docker, start a service or change your shell settings.

Open the menu from any directory.

```bash
~/rahKit/rahkit
```

Next, [add a profile and test the connection](#start-the-proxy).

## Transfer rahKit manually

Only the machine downloading the files needs GitHub access. A laptop can transfer the files even if the two VPSs cannot reach each other.

### 1. Check the VPS architecture

Run `uname -m` **on the target VPS**. On a connected computer, download **both files** from the matching row.

| VPS output | Linux bundle | Checksum |
| --- | --- | --- |
| `x86_64` or `amd64` | [rahKit-linux-amd64.tar.gz](https://github.com/mojtabaesl/rahKit/releases/download/v0.1.0/rahKit-linux-amd64.tar.gz) | [rahKit-linux-amd64.tar.gz.sha256](https://github.com/mojtabaesl/rahKit/releases/download/v0.1.0/rahKit-linux-amd64.tar.gz.sha256) |
| `aarch64` or `arm64` | [rahKit-linux-arm64.tar.gz](https://github.com/mojtabaesl/rahKit/releases/download/v0.1.0/rahKit-linux-arm64.tar.gz) | [rahKit-linux-arm64.tar.gz.sha256](https://github.com/mojtabaesl/rahKit/releases/download/v0.1.0/rahKit-linux-arm64.tar.gz.sha256) |

Keep the original filenames. GitHub’s automatic **Source code** downloads omit the executables.

### 2. Upload both files

On your **laptop**, open a terminal in the download folder. Replace `user@vps` with your SSH login. For ARM64, change `amd64` to `arm64` in steps 2 and 3.

```bash
scp rahKit-linux-amd64.tar.gz rahKit-linux-amd64.tar.gz.sha256 user@vps:
```

The trailing `:` sends the files to the remote home directory. If SCP is unavailable, use SFTP or your provider’s file manager to put both files in that directory.

### 3. Verify and unpack on the VPS

Log in as the account that received the files. If you used an untrusted transfer route, compare the archive digest with the original on your connected computer before extracting.

```bash
cd "$HOME" &&
sha256sum -c rahKit-linux-amd64.tar.gz.sha256 &&
mkdir -m 700 rahKit &&
tar -xzf rahKit-linux-amd64.tar.gz --no-same-owner --strip-components=1 -C rahKit &&
./rahKit/rahkit
```

You should see `OK` and the menu. A failed checksum or an existing `rahKit` directory stops the sequence.

## Start the proxy

In the menu, choose **1** to add a profile, **2** to start it and **14** to test connectivity. Choose **0** to leave the menu. Xray keeps running in the background.

For the command line, **run the remaining examples from `~/rahKit`** on each machine.

```bash
cd ~/rahKit
./rahkit add main
```

Paste one `vless://`, `ss://`, `trojan://` or `vmess://` link at the hidden prompt and press Enter. The link stays out of your shell history.

```bash
./rahkit start main
./rahkit doctor
```

Compare **Direct** and **Proxy**. If GitHub fails directly but returns `200` through the proxy, you can use the proxied commands below. Docker Registry returning `401` at `/v2/` is a normal authentication challenge. A listening port alone does not confirm that the remote server is reachable.

| Local proxy | Address |
| --- | --- |
| HTTP / HTTPS | `http://127.0.0.1:10809` |
| SOCKS5 with remote DNS | `socks5h://127.0.0.1:10808` |

Both listeners are local to the VPS. Other processes on that host can use them. After a reboot, run `./rahkit start` to reconnect. Use `./rahkit stop` to shut down the proxy.

<details>
<summary>Manage profiles and import an Xray configuration</summary>

```bash
./rahkit status
./rahkit profiles
./rahkit add backup
./rahkit stop
./rahkit start backup
```

Use `./rahkit start` to reuse the selected profile. Run `./rahkit stop` before moving the folder or replacing the kit.

For provider-specific options, run `./rahkit add custom /path/to/outbound.json`. Supply a trusted proxy outbound or an Xray config with exactly one supported outbound. rahKit supplies its own listeners and ignores other top-level settings. Common VLESS transports include TCP, WebSocket, gRPC and XHTTP, with TLS or REALITY where applicable. Shadowsocks plugins are unsupported.

**Keep `state/` private.** Profiles and the active config contain plaintext credentials. Share only clean release archives. To delete a profile, stop it and remove its JSON file from `state/profiles/`.

</details>

## Run commands and scripts

```bash
./rahkit run curl -fsSI https://github.com
./rahkit run bash /path/to/setup.sh
./rahkit run 'curl -fsSL https://example.com | wc -c'
./rahkit shell
```

Quote a whole pipeline so Bash runs every stage inside the proxied environment. Use `exit` to leave the proxied shell. Review downloaded scripts before running them.

`run` and `shell` set proxy environment variables for the child process. Apps that ignore those variables can connect directly. System routing, Docker daemon settings and container networking stay unchanged.

## Install Docker

If the proxy passed the connectivity test, run the following as root on Ubuntu or Debian.

```bash
./rahkit install proxy
```

With working direct access, use `./rahkit install direct` instead. Both modes use the distribution’s APT repositories, install `docker.io` and include Compose when available. Ubuntu needs the `universe` component. APT shows planned changes. Existing Docker installations are left alone.

Check the engine with `docker info` and the Compose plugin with `docker compose version`. Some distributions only provide the older `docker-compose` command. Installing Docker can start services and change host networking.

## Pull images

With Xray running and Docker available, use `pull` to fetch images through the proxy and load them into the local Docker daemon.

```bash
./rahkit pull nginx:alpine redis:7
docker image ls
```

Use `./rahkit pull --direct nginx:alpine` on a connected host. The bundled crane client downloads one image at a time into temporary storage. Leave room for both the download and Docker’s own storage.

**For Compose v2**, point to your project file. The second command starts the stack using local images.

```bash
./rahkit pull -f /srv/app/compose.yml
docker compose -f /srv/app/compose.yml up -d --pull never
```

Build and tag any build-only services separately. You can also use `-f /srv/app/compose.yml` in place of the image list for `fetch` and `export`.

## Transfer Docker images

Use this route when the target cannot reach a registry. The target needs Docker, but it does not need a working proxy.

### 1. Create an archive on a connected Linux machine

**Fetch from a registry without installing Docker.** Choose the platform of the **receiving** VPS. For ARM64, use `linux/arm64`.

```bash
./rahkit fetch --direct --platform=linux/amd64 app.tar nginx:alpine redis:7
```

**Or export images already in Docker.** Check that the local images match the target architecture.

```bash
./rahkit export app.tar.gz nginx:alpine redis:7
```

Both commands create an archive and a matching `.sha256` file. Use a fresh filename for each transfer. The examples below use `app.tar`. For an export, substitute `app.tar.gz` throughout.

### 2. Move the archive and checksum

**If the VPSs can reach each other**, run this on the sending server. It uses SFTP with a known SSH host and key-based login.

```bash
./rahkit send app.tar user@iran-vps
```

Retry the same command to resume an interrupted upload of the **same archive**.

**If only your laptop can reach both servers**, run these commands on your laptop. Replace both SSH logins.

```bash
scp user@foreign-vps:rahKit/app.tar .
scp user@foreign-vps:rahKit/app.tar.sha256 .
scp app.tar app.tar.sha256 user@iran-vps:
```

### 3. Import on the receiving VPS

```bash
cd ~/rahKit
./rahkit import ~/app.tar
docker image ls
```

rahKit checks the adjacent checksum before calling `docker image load`. Loading can replace local tags. Image archives exclude running container state, volumes and external configuration files.

## Install Docker offline

If the target also needs Docker itself, use a trusted helper VPS with **the same distribution, release, architecture and compatible APT sources**. Install rahKit on both machines first.

1. **Target VPS** — Run `./rahkit install snapshot ./target`. Copy the new `target/` folder into the helper’s `~/rahKit/`. It contains the target’s installed package inventory.
2. **Connected helper** — As root, run `./rahkit install prepare ./target`. This refreshes APT metadata and downloads packages for the target. Transfer the resulting `target/packages/` directory to `~/rahKit/packages/` on the target.
3. **Target VPS** — As root, run `./rahkit install offline ./packages`. The installer checks the release, CPU and package hashes before using local packages with online sources disabled. Verify with `docker info`.

Keep the target’s packages unchanged between steps. If dependencies are missing, check source compatibility and prepare a fresh snapshot in a new directory. Use a trusted channel for archives and checksums, since anyone who can replace both can also change the expected hash.

## DNS and APT mirrors

| Command | What it checks |
| --- | --- |
| `./rahkit doctor` | Direct and proxied HTTPS responses from GitHub, Docker and Debian |
| `./rahkit dns` | Public IPv4 answers and average lookup time from Iranian and international DNS resolvers |
| `./rahkit dns test 1.1.1.1 9.9.9.9` | Only the resolver addresses you supply |
| `./rahkit mirror` | Direct download time for release and update metadata for this OS |

Testing leaves settings unchanged. DNS tests send queries directly to the listed resolvers. A fast public answer alone cannot prove correctness.

<details>
<summary>Apply a resolver or mirror and undo the change</summary>

On hosts with `systemd-resolved`, check `resolvectl status` and replace `eth0` with the actual interface. The change is temporary. Resetting reverts **all runtime overrides** on the interface.

| Apply | Undo |
| --- | --- |
| `./rahkit dns set eth0 1.1.1.1` | `./rahkit dns reset eth0` |

Choose a working mirror from the results for your distribution. The example below is for Ubuntu AMD64. Selection affects only rahKit’s APT operations. The official security repository must remain reachable.

| Apply | Undo |
| --- | --- |
| `./rahkit mirror set https://archive.ubuntu.com/ubuntu` | `./rahkit mirror reset` |

</details>

## Troubleshooting

| Symptom | Next step |
| --- | --- |
| The installer fails to download | Use [manual transfer](#transfer-rahkit-manually). Access to GitHub’s website alone may be insufficient for release assets. |
| `Exec format error` | Check `uname -m` on the VPS and choose the matching bundle. |
| `port 10808 or 10809 already in use` | Check `ss -ltnp` for the process holding the port. Run `./rahkit status` before starting another copy. |
| Proxy is listening but requests fail | Run `./rahkit doctor` and inspect `state/xray.log` privately. Check DNS for the upstream hostname or try a different profile. |
| `docker pull` still fails | Use `./rahkit pull IMAGE:TAG`. Docker’s daemon does its own networking. |
| Checksum mismatch | Stop and transfer both files again from the trusted source. |

Run `./rahkit help` for the full command list.

<details>
<summary>Build from source</summary>

On a connected build machine, install Go 1.23+, Bash, `file`, `curl`, `unzip`, `tar`, `gzip` and `shasum`. From the repository root, run the following.

```bash
go test ./...
./build.sh amd64 arm64
```

The bundles and checksums appear in `dist/`. `fetch.sh` verifies pinned upstream downloads for [Xray-core](https://github.com/XTLS/Xray-core) and [crane](https://github.com/google/go-containerregistry). Both licenses ship with the binaries. Set `XRAY_TEST` to the path of a native Xray binary to validate sample profiles during testing.

</details>

The terminal menu takes inspiration from [XRayMesh](https://github.com/Erfan-XRay/XRayMesh). The network tools draw on [Paqet Tunnel Manager](https://github.com/behzadea12/Paqet-Tunnel-Manager), [IranDNSFinder](https://github.com/alinezamifar/IranDNSFinder) and [DetectUbuntuMirror](https://github.com/alinezamifar/DetectUbuntuMirror).
