# TouchHub

Self-hosted replacement for the Bose SoundTouch cloud, which Bose shut down on 2026-05-06. TouchHub keeps presets,
internet radio and multiroom working on unmodified speakers, moves speakers over in a few clicks, and comes with a
web UI (installable as an app) and an Android app.

- **Cloud emulation**: the speakers' marge, BMX, orion, update and stats endpoints, served locally.
- **Migration**: telnet, SSH or USB stick; backup first, five-point verification, revert at any time. Firmware is never touched.
- **Radio**: radio-browser.info search, favorites, a stream proxy for http/https/HLS, song titles from the stream.
- **Control**: presets, sources, volume with safety limits and night quiet hours, persistent multiroom groups, play everywhere, a speaker menu in the player to add speakers or move playback, alarms, sleep timer, ST300 soundbar settings.
- **Speaker settings**: Bluetooth pairing, display clock (kept in time), auto-off, AUX name, recently played (TuneIn included), announcements, copy presets, stereo pair, Wi-Fi change, factory reset.
- **Household access**: on the home network everyone can listen and operate without an account; settings stay with the admin, guests on a guest network need a login.
- **Automation**: gentle alarms, fading sleep timers, start volume per speaker, outgoing webhooks for Home Assistant and co.
- **Music library**: a music folder on the server (upload in the browser) and the DLNA servers of your network, played as queue.
- **API**: REST + WebSocket under `/api/v1`, OpenAPI 3.1, every action also in `touchhub-cli`.

## Quickstart

### Raspberry Pi, Debian, Ubuntu

On the machine that should run TouchHub (Raspberry Pi OS 32 or 64 bit, Debian 12 or newer, Ubuntu 22.04 or newer;
amd64, arm64 or armhf with systemd):

```bash
curl -fsSL https://raw.githubusercontent.com/mortendnk/TouchHub/main/deploy/install.sh | sudo bash
```

The script installs ffmpeg and avahi if missing, downloads the release for your architecture, checks its checksum
(and its signature if `cosign` is installed), sets TouchHub up as the systemd service `touchhubd` and prints the URL,
the web login and the API key. Configuration lives in `/etc/touchhub/config.yaml`, data in `/var/lib/touchhub`.
Run the same command again to update; configuration and data are kept. A Raspberry Pi 3 or newer is plenty.

### Proxmox LXC

On the Proxmox host, as root:

```bash
bash -c "$(curl -fsSL https://raw.githubusercontent.com/mortendnk/TouchHub/main/deploy/proxmox/create-lxc.sh)"
```

The script creates an unprivileged Debian 12 container on `vmbr0`, installs TouchHub and prints the URL, the
web login and the API key.

### Then

Open the URL, sign in, and under **Verwalten** pick a speaker and press **Migrieren**.

## Fixed address or DNS name

Speakers are given the server's address when they are migrated and keep it. Two ways to keep that working:

- **Reserve the IP address** of the TouchHub machine in your router (FRITZ!Box: *Heimnetz > Netzwerk > Gerät bearbeiten >
  Immer die gleiche IPv4-Adresse*).
- **Use a DNS name** instead, so nothing has to be set in the router: most routers give their DHCP clients a name
  (FRITZ!Box: `<hostname>.fritz.box`, many others `<hostname>.lan` or `.home`). The installers print the name they find,
  and *Verwalten > System* shows whether the speakers' address is an IP or a name and suggests one. Set it with
  `PUBLIC_URL` on install or update, then press **Migrieren** again on each speaker:

  ```bash
  curl -fsSL https://raw.githubusercontent.com/mortendnk/TouchHub/main/deploy/install.sh | sudo PUBLIC_URL=http://touchhub.fritz.box:8000 bash
  ```
  ```bash
  CTID=109 PUBLIC_URL=http://touchhub.fritz.box:8000 bash -c "$(curl -fsSL https://raw.githubusercontent.com/mortendnk/TouchHub/main/deploy/proxmox/create-lxc.sh)"
  ```

  Use the router's name, not a `.local` (mDNS) name: speakers do not resolve those.

Speakers themselves need no fixed address: TouchHub finds a speaker with a new IP address again by its device ID
within a minute. A speaker can also be added by DNS name (*Verwalten > Lautsprecher*); it keeps that name.

## Update

Run the install command again; configuration, data and the web login are kept:

- **Raspberry Pi, Debian, Ubuntu:**
  ```bash
  curl -fsSL https://raw.githubusercontent.com/mortendnk/TouchHub/main/deploy/install.sh | sudo bash
  ```
- **Proxmox LXC** (on the Proxmox host; `CTID` is your container's number):
  ```bash
  CTID=109 bash -c "$(curl -fsSL https://raw.githubusercontent.com/mortendnk/TouchHub/main/deploy/proxmox/create-lxc.sh)"
  ```
- **Docker:** `docker compose -f deploy/docker/compose.yaml pull && docker compose -f deploy/docker/compose.yaml up -d`
  (or `--build` when you build from source).
- **Android app:** install `touchhub-android-<version>.apk` from the
  [latest release](https://github.com/mortendnk/TouchHub/releases/latest) over the installed app.

Inside the machine `sudo -u touchhub touchhub-cli update` does the same as the install command. A specific version:
`TOUCHHUB_VERSION=v0.13.1` in front of `bash`. Changes are listed in the [changelog](CHANGELOG.md).

## Other ways to run it
- **Docker**: set `TOUCHHUB_PUBLIC_URL` in `deploy/docker/compose.yaml` to the host's fixed LAN address, then
  `docker compose -f deploy/docker/compose.yaml up -d --build`. Host networking is required (discovery and speaker
  callbacks). Create the web login with
  `docker compose -f deploy/docker/compose.yaml exec touchhub touchhub-cli password --generate --config /data/config.yaml`.
  Released images: `ghcr.io/mortendnk/touchhub` (amd64, arm64).
- **From source**: `make build` (needs Go and Node), then `bin/touchhubd -config config.yaml`.
- **Android**: install `touchhub-android-<version>.apk` from the release, then scan the QR code shown under
  *Verwalten > Android-App verbinden*. See [android/README.md](android/README.md).

## Development
```bash
make test lint                  # Go tests and golangci-lint
make web-dev                    # web UI with hot reload, proxying to a touchhubd on :8000
make fakebox                    # a simulated ST20 on 127.0.0.1
make bundle                     # dist/ bundle for create-lxc.sh (TOUCHHUB_BUNDLE=...)
cd android && ./gradlew testDebugUnitTest assembleRelease
```

## Documentation
[Architecture](docs/ARCHITECTURE.md) · [Migration](docs/MIGRATION.md) · [API](docs/API.md) ·
[Troubleshooting and security](docs/TROUBLESHOOTING.md) · [Decisions](docs/DECISIONS.md) ·
[Device notes](docs/DEVICE-NOTES.md) · [Acceptance](docs/ACCEPTANCE.md) · [Changelog](CHANGELOG.md)

## License
MIT. TouchHub uses [gesellix/bose-soundtouch](https://github.com/gesellix/bose-soundtouch) (MIT) as a Go module.
ffmpeg is called as a separate program and is not part of the TouchHub binaries.
