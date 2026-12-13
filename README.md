# rahKit

Run commands through Xray, install Docker, and move images between Linux servers when international connectivity is unreliable.

**Ubuntu & Debian** · **AMD64 & ARM64** · [Download v0.3.0](https://github.com/mojtabaesl/rahKit/releases/tag/v0.3.0) · [APT mirrors](#apt-mirror-manager) · [Uninstall](#uninstall) · [Troubleshooting](#troubleshooting)

Each bundle includes rahKit, Xray and the crane registry client. You can start the proxy without installing packages, running APT or compiling Go.

| What can your VPS reach? | Start here |
| --- | --- |
| GitHub and release downloads | [Install with one command](#install-with-one-command) |
| Your laptop or another server, but GitHub is blocked | [Transfer rahKit manually](#transfer-rahkit-manually) |
| An Xray server, but package or image downloads fail | [Start the proxy](#start-the-proxy) → [Install Docker](#install-docker) → [Pull images](#pull-images) |
| No working international route, even through Xray | [Prepare Docker packages offline](#install-docker-offline) or [transfer images](#transfer-docker-images) |

## Install with one command

Run this on the **Linux VPS** as root or as a user with `sudo`. It needs Bash, `curl`, `tar`, `gzip` and `sha256sum`.

```bash
curl -fsSL https://raw.githubusercontent.com/mojtabaesl/rahKit/v0.3.0/install.sh | bash
```

Open the menu from **any directory**. The capital **K** matters.

```bash
rahKit
```

Use **↑ / ↓** or **j / k** to move, type a number to jump and press **Enter** to select. **Esc** returns from a picker or closes the main menu. Use `rahKit help` for direct commands.

The [installer](https://github.com/mojtabaesl/rahKit/blob/v0.3.0/install.sh) detects your CPU and verifies the release against a pinned SHA-256 digest. It links `/usr/local/bin/rahKit` to the versioned program under `/usr/local/lib/rahKit/`. It leaves shell settings and Docker unchanged. If your PATH omits `/usr/local/bin`, run `/usr/local/bin/rahKit`.

**Upgrading from v0.2.x?** Run the new installer above and check `rahKit --version`. Existing profiles stay in place. If Xray is running, use `rahKit stop` and `rahKit start` to switch it to the new bundle.

**Upgrading from v0.1.0?** If the old proxy is running, stop it with `~/rahKit/rahkit stop` first. Run the new installer above, then `rahKit profiles` and `rahKit start`. The original folder stays in place. The v0.1.0 installer still installs the old portable version.

> Profiles, logs and settings live in `~/rahKit/state/` for each account. Use the same account for all proxy operations. To install Docker through the proxy, enter a root session with `sudo -i` before adding and starting the profile. A regular user’s profile is separate from root’s.

Next, [add a profile and test the connection](#start-the-proxy).

## Transfer rahKit manually

Only the computer downloading the files needs GitHub access. If the two VPSs cannot reach each other, use a laptop to carry the files.

### 1. Check the VPS architecture

Run `uname -m` **on the target VPS**. On a connected computer, download [install.sh](https://github.com/mojtabaesl/rahKit/releases/download/v0.3.0/install.sh) and the **Linux bundle** from the matching row. The installer has the expected checksums built in.

| VPS output | Linux bundle | Checksum |
| --- | --- | --- |
| `x86_64` or `amd64` | [rahKit-linux-amd64.tar.gz](https://github.com/mojtabaesl/rahKit/releases/download/v0.3.0/rahKit-linux-amd64.tar.gz) | [rahKit-linux-amd64.tar.gz.sha256](https://github.com/mojtabaesl/rahKit/releases/download/v0.3.0/rahKit-linux-amd64.tar.gz.sha256) |
| `aarch64` or `arm64` | [rahKit-linux-arm64.tar.gz](https://github.com/mojtabaesl/rahKit/releases/download/v0.3.0/rahKit-linux-arm64.tar.gz) | [rahKit-linux-arm64.tar.gz.sha256](https://github.com/mojtabaesl/rahKit/releases/download/v0.3.0/rahKit-linux-arm64.tar.gz.sha256) |

Keep the original filenames. GitHub’s automatic **Source code** downloads omit the executables.

### 2. Upload both files

On your **laptop**, open a terminal in the download folder. Replace `user@vps` with your SSH login. For ARM64, change `amd64` to `arm64` in steps 2 and 3.

```bash
scp install.sh rahKit-linux-amd64.tar.gz user@vps:
```

The trailing `:` sends the files to the remote home directory. If SCP is unavailable, use SFTP or your provider’s file manager to put both files in that directory.

### 3. Install on the VPS

Log in as the account that received the files. Use a trusted copy of `install.sh`. Supplying the local archive skips the network download.

```bash
cd "$HOME" && bash install.sh ./rahKit-linux-amd64.tar.gz
rahKit
```

**Prefer a portable copy without root?** Download the matching checksum file alongside the archive. From the directory containing both files, run the following for AMD64. Use `./rahkit` inside the extracted folder in place of `rahKit` throughout this guide.

```bash
sha256sum -c rahKit-linux-amd64.tar.gz.sha256 &&
mkdir -m 700 rahKit &&
tar -xzf rahKit-linux-amd64.tar.gz --no-same-owner --strip-components=1 -C rahKit &&
cd rahKit && ./rahkit
```

## Start the proxy

In the menu, choose **1** to add a profile, **2** to start it and **14** to test connectivity. Choose **0** to leave the menu. Xray keeps running in the background.

For the command line, start by naming your first profile.

```bash
rahKit add main
```

Paste one `vless://`, `ss://`, `trojan://` or `vmess://` link and press Enter. **The link is visible as you paste** and may remain in terminal scrollback or a session recording. The prompt keeps it out of your shell history. For a private alternative, store the link in a protected file and use `rahKit add main /path/to/link.txt` instead.

```bash
rahKit start main
rahKit doctor
```

Compare **Direct** and **Proxy**. If GitHub fails directly but returns `200` through the proxy, you can use the proxied commands below. Docker Registry returning `401` at `/v2/` is a normal authentication challenge. A listening port alone does not confirm that the remote server is reachable.

| Local proxy | Address |
| --- | --- |
| HTTP / HTTPS | `http://127.0.0.1:10809` |
| SOCKS5 with remote DNS | `socks5h://127.0.0.1:10808` |

Both listeners are local to the VPS. Other processes on that host can use them. After a reboot, run `rahKit start` to reconnect. Use `rahKit stop` to shut down the proxy.

<details>
<summary>Manage profiles and import an Xray configuration</summary>

```bash
rahKit status
rahKit profiles
rahKit add backup
rahKit stop
rahKit start backup
```

Use `rahKit start` to reuse the selected profile. Run `rahKit stop` before moving the folder or replacing the kit.

For provider-specific options, run `rahKit add custom /path/to/outbound.json`. Supply a trusted proxy outbound or an Xray config with exactly one supported outbound. rahKit supplies its own listeners and ignores other top-level settings. Common VLESS transports include TCP, WebSocket, gRPC and XHTTP, with TLS or REALITY where applicable. Shadowsocks plugins are unsupported.

**Keep `~/rahKit/state/` private.** Profiles and the active config contain plaintext credentials. Share only clean release archives. To delete a profile, stop it and remove its JSON file from `~/rahKit/state/profiles/`.

</details>

## Run commands and scripts

```bash
rahKit run curl -fsSI https://github.com
rahKit run bash /path/to/setup.sh
rahKit run 'curl -fsSL https://example.com | wc -c'
rahKit shell
```

Quote a whole pipeline so Bash runs every stage inside the proxied environment. Use `exit` to leave the proxied shell. Review downloaded scripts before running them.

`run` and `shell` set proxy environment variables for the child process. Apps that ignore those variables can connect directly. System routing, Docker daemon settings and container networking stay unchanged.

## Install Docker

If the proxy passed the connectivity test, run the following as root on Ubuntu or Debian.

```bash
rahKit install proxy
```

With working direct access, use `rahKit install direct` instead. Both modes use the distribution’s APT repositories, install `docker.io` and include Compose when available. Ubuntu needs the `universe` component. APT shows planned changes. Existing Docker installations are left alone.

Check the engine with `docker info` and the Compose plugin with `docker compose version`. Some distributions only provide the older `docker-compose` command. Installing Docker can start services and change host networking.

## Pull images

With Xray running and Docker available, use `pull` to fetch images through the proxy and load them into the local Docker daemon.

```bash
rahKit pull nginx:alpine redis:7
docker image ls
```

Use `rahKit pull --direct nginx:alpine` on a connected host. The bundled crane client downloads one image at a time into temporary storage. Leave room for both the download and Docker’s own storage.

**For Compose v2**, point to your project file. The second command starts the stack using local images.

```bash
rahKit pull -f /srv/app/compose.yml
docker compose -f /srv/app/compose.yml up -d --pull never
```

Build and tag any build-only services separately. You can also use `-f /srv/app/compose.yml` in place of the image list for `fetch` and `export`.

## Transfer Docker images

Use this route when the target cannot reach a registry. The target needs Docker, but it does not need a working proxy.

### 1. Create an archive on a connected Linux machine

Run `cd ~` first so the laptop transfer commands below can find the archive.

**Fetch from a registry without installing Docker.** Choose the platform of the **receiving** VPS. For ARM64, use `linux/arm64`.

```bash
rahKit fetch --direct --platform=linux/amd64 app.tar nginx:alpine redis:7
```

**Or export images already in Docker.** Check that the local images match the target architecture.

```bash
rahKit export app.tar.gz nginx:alpine redis:7
```

Both commands create an archive and a matching `.sha256` file. Use a fresh filename for each transfer. The examples below use `app.tar`. For an export, substitute `app.tar.gz` throughout.

### 2. Move the archive and checksum

**If the VPSs can reach each other**, run this on the sending server. It uses SFTP with a known SSH host and key-based login.

```bash
rahKit send app.tar user@iran-vps
```

Retry the same command to resume an interrupted upload of the **same archive**.

**If only your laptop can reach both servers**, run these commands on your laptop. Replace both SSH logins.

```bash
scp user@foreign-vps:app.tar .
scp user@foreign-vps:app.tar.sha256 .
scp app.tar app.tar.sha256 user@iran-vps:
```

### 3. Import on the receiving VPS

```bash
rahKit import ~/app.tar
docker image ls
```

rahKit checks the adjacent checksum before calling `docker image load`. Loading can replace local tags. Image archives exclude running container state, volumes and external configuration files.

## Install Docker offline

If the target also needs Docker itself, use a trusted helper VPS with **the same distribution, release, architecture and compatible APT sources**. Install rahKit on both machines first. Run these commands from the respective home directories (`cd ~`).

1. **Target VPS** — Run `rahKit install snapshot ./target`. Copy the new `target/` folder into the helper’s home directory. It contains the target’s installed package inventory.
2. **Connected helper** — As root, run `rahKit install prepare ./target`. This refreshes APT metadata and downloads packages for the target. Transfer the resulting `target/packages/` directory to `~/packages/` on the target.
3. **Target VPS** — As root, run `rahKit install offline ./packages`. The installer checks the release, CPU and package hashes before using local packages with online sources disabled. Verify with `docker info`.

Keep the target’s packages unchanged between steps. If dependencies are missing, check source compatibility and prepare a fresh snapshot in a new directory. Use a trusted channel for archives and checksums, since anyone who can replace both can also change the expected hash.

## APT mirror manager

Choose **13 → 1** in the menu or use the commands below. The benchmark runs on the VPS over its direct connection, even when Xray is running.

```bash
rahKit mirror test --iran
```

To select the fastest measured mirror and make it the default for **system-wide APT**, run this as root. Review the proposed URLs and files, then type `y` to apply. Pressing Enter cancels.

```bash
rahKit mirror auto
```

| Command | Effect |
| --- | --- |
| `rahKit mirror test` | Benchmark all candidates without changing settings |
| `rahKit mirror test --international` | Test only international candidates |
| `rahKit mirror auto --iran` | Recommend the fastest Iranian archive and ask before applying |
| `rahKit mirror pick` | Select a ranked result by number or paste an HTTPS URL |
| `rahKit mirror apply HTTPS_URL` | Test a specific archive and preview a system-wide switch |
| `rahKit mirror current` | Show recognized distribution sources and this account’s override |
| `rahKit mirror restore` | Restore the previous backed-up configuration without requiring internet |
| `rahKit mirror official` | Test and switch to the official distribution repositories |

**How ranking works.** Up to four tests run concurrently. Each checks release and update metadata for the distribution and CPU, then reads up to 1 MiB from the compressed package index. Results rank by measured KiB/s with response time as the tiebreaker. Ubuntu AMD64 has 10 Iranian and 11 international candidates. ARM64 and Debian use separate lists. These are sample speeds, which vary with network load.

**What changes.** rahKit checks the security suite separately before applying. Ubuntu can use a verified security suite on a mirror or the official security server. Debian uses its official security repository. Region filters apply to archive selection. Security checks and APT itself may still contact other hosts.

Only recognized active distribution entries for this release are eligible in `/etc/apt/sources.list` and `/etc/apt/sources.list.d/*.list` or `*.sources`. Third-party repositories, disabled entries and unrecognized URLs stay unchanged. Complex deb822 entries with multiple URIs or folded URI or suite fields are skipped. Existing components, options and signing keys are preserved.

**Recovery.** Before switching, rahKit saves changed files in a private timestamped backup under `/etc/apt/rahkit-backups/`. It runs `apt-get update` with strict error handling and restores the previous source files on failure. An unreachable third-party repository can also cause rollback. Manual restore refuses to overwrite subsequent edits. After restoring, run `apt-get update` when connected. Uninstalling rahKit leaves system APT settings and backups in place. Restore first if you want to undo the change.

**Only change rahKit’s Docker installer.** Use `rahKit mirror set HTTPS_URL` to save a per-account override, or `rahKit mirror reset` to clear it. An existing override takes precedence over system sources for rahKit’s APT operations. Neither command changes system APT files.

## DNS and connectivity

`rahKit doctor` compares direct and proxied HTTPS responses. `rahKit dns` ranks Iranian and international DNS resolvers by public IPv4 answers and average lookup time. Use `rahKit dns test 1.1.1.1 9.9.9.9` to test only specific resolvers. Tests send queries directly to those resolvers and do not change DNS settings.

On hosts with `systemd-resolved`, check `resolvectl status` and replace `eth0` with the actual interface. The change is temporary. Resetting reverts **all runtime overrides** on the interface.

| Apply | Undo |
| --- | --- |
| `rahKit dns set eth0 1.1.1.1` | `rahKit dns reset eth0` |

## Uninstall

Choose **16 · Uninstall rahKit** in the menu or run the following command from the account that started the proxy.

```bash
rahKit uninstall
```

| Option | Data kept | Confirmation |
| --- | --- | --- |
| **1 · Uninstall** (`rahKit uninstall --keep`) | Profiles, settings and logs | Type `UNINSTALL` |
| **2 · Complete uninstall** (`rahKit uninstall --purge`) | No saved rahKit profiles, settings or logs for this account | Type `PURGE` |
| **0 · Cancel** | Everything | No changes |

Both removal options stop this account’s rahKit proxy. **Global removal affects all users** and may prompt for sudo. It removes the `rahKit` command and managed releases under `/usr/local/lib/rahKit/`. Have other users stop their proxies first. Their profiles and logs are left alone. Run the command as your usual account, since starting it with `sudo` selects root’s data.

For a portable bundle, run `./rahkit uninstall` inside the extracted folder. This removes only that portable copy. Uninstall leaves Docker, images, exported archives, system DNS settings and unrelated files untouched. If you also used an older portable copy at `~/rahKit`, remember that it shares its state with the global installation.

## Troubleshooting

| Symptom | Next step |
| --- | --- |
| The installer fails to download | Use [manual transfer](#transfer-rahkit-manually). Access to GitHub’s website alone may be insufficient for release assets. |
| `Exec format error` | Check `uname -m` on the VPS and choose the matching bundle. |
| `port 10808 or 10809 already in use` | Check `ss -ltnp` for the process holding the port. Run `rahKit status` before starting another copy. |
| Proxy is listening but requests fail | Run `rahKit doctor` and inspect `~/rahKit/state/xray.log` privately. Check DNS for the upstream hostname or try a different profile. |
| `docker pull` still fails | Use `rahKit pull IMAGE:TAG`. Docker’s daemon does its own networking. |
| Checksum mismatch | Stop and transfer both files again from the trusted source. |

Run `rahKit help` for the full command list.

<details>
<summary>Build from source</summary>

On a connected build machine, install Go 1.25+, Bash, `file`, `curl`, `unzip`, `tar`, `gzip` and `shasum`. From the repository root, run the following.

```bash
go test ./...
./build.sh amd64 arm64
```

The bundles and checksums appear in `dist/`. `fetch.sh` verifies pinned upstream downloads for [Xray-core](https://github.com/XTLS/Xray-core) and [crane](https://github.com/google/go-containerregistry). The bundles include upstream licenses. The interactive menu uses Bubble Tea and Lip Gloss, compiled into the CLI. Set `XRAY_TEST` to the path of a native Xray binary to validate sample profiles during testing.

</details>

