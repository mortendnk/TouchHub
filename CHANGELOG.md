# Changelog

## Unreleased

### Phase 2: Cloud emulation and migration
- `internal/cloudemu`: marge/BMX/orion via gesellix handlers, own swupdate (empty by default, per-device opt-in with explicit approval) and stats counters.
- `internal/migrate`: scan, firmware check, backup (SQLite + files), telnet 17000 and SSH/XML methods, USB assistant, reboot wait, five-axis verify, revert to Bose or to a backup (optionally with presets), foreign preset import.
- `internal/media`: stream proxy (passthrough with ICY headers, playlist resolution, ffmpeg for HLS), orion preset locations.
- `internal/store` (SQLite, pure Go) and `internal/config` (YAML + env).
- Fake device: two-layer URL model, SSH server with virtual filesystem, USB stick simulation, `/setMargeAccount`.
- CLI: `migrate scan|start|verify|revert`, `usb prepare`, `firmware approve|revoke`, `backup list`.
- API v1 migration endpoints with API key, remote CLI mode (`--api`), Proxmox LXC script with local bundle install.
- Real ST20 migrated from no-marge.com/soundploy to TouchHub over telnet; hardware preset 1 plays radio through the stream proxy.
- Radio verify now requires `PLAY_STATE` (buffering alone no longer passes); the LXC script reports the address touchhubd actually uses.

### Phase 1: Foundation
- Monorepo layout, Makefile, CI workflow (Go vet/test/race/lint, web and Android jobs activate once those projects exist).
- `internal/fakedevice`: simulated SoundTouch speaker (XML API 8090, gabbo WebSocket 8080, UPnP AVTransport 8091, telnet 17000 with open/closed/unsupported modes, SSH banner) with ST10, ST20, ST30 and ST300 profiles based on captures from real devices.
- `internal/devices`: endpoint parsing, model capability profiles, marge URL classification, firmware checks, read-only inspection, discovery (SSDP, mDNS, subnet scan, manual hosts).
- `media.ResolveForeignStation`: decodes station data from community and Bose orion preset URLs.
- `touchhub-cli discover` and `touchhub-cli device info`; `touchhub-fakebox`; `touchhubd` skeleton with `/health`.
