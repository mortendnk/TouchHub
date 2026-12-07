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
web login and the API key. Run it again to update; with several containers name the right one, e.g.
`CTID=109 bash -c "$(curl ...)"`.

### Then

Open the URL, sign in, and under **Verwalten** pick a speaker and press **Migrieren**. Reserve the machine's IP
address in your router: speakers keep the address they were given. `touchhub-cli update` updates from inside too.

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
