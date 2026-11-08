# Architecture

TouchHub keeps Bose SoundTouch speakers fully usable after the Bose cloud shutdown on 2026-05-06. Speakers stay on stock firmware; the only change made to them is pointing the four cloud URLs of `SoundTouchSdkPrivateCfg.xml` at TouchHub.

```
Proxmox LXC "touchhub"
  touchhubd (single static Go binary)
    cloudemu     marge, bmx registry, swupdate ("no update"), stats sink   <- speakers (HTTP)
    devices      discovery, registry, WebSocket subscriber per speaker, health
    migrate      probe, telnet 17000, SSH/XML, USB assistant, backup, revert
    media        RadioBrowser, stream proxy, presets, artwork
    automation   timers, scenes, webhooks, MQTT
    api          REST + WebSocket /api/v1, OpenAPI 3.1
    web          embedded PWA (control + admin)

Android app  <- JSON/WS ->  touchhubd
Android app  <- XML 8090 / WS 8080 / UPnP 8091 ->  speakers (direct mode, works without server)
```

## Packages (server/)
| Package | Purpose |
|---|---|
| `cmd/touchhubd` | daemon |
| `cmd/touchhub-cli` | CLI; every API action is also a CLI command |
| `cmd/touchhub-fakebox` | runs a simulated speaker for development |
| `internal/fakedevice` | simulated speaker: XML API, gabbo WebSocket, UPnP AVTransport, telnet 17000, SSH banner, model profiles ST10/ST20/ST30/ST300 |
| `internal/devices` | endpoints, model capability profiles, read-only inspection, discovery, device manager (live state, WebSocket per speaker, groups) |
| `internal/media` | radio-browser search, stream proxy with ICY titles, foreign preset decoder, preset content items |
| `internal/cloudemu` | speaker-facing cloud: marge, BMX, orion, swupdate, stats |
| `internal/migrate` | scan, backup, telnet/SSH/USB migration, verify, revert |
| `internal/api` | REST + WebSocket `/api/v1`, auth, OpenAPI document |
| `internal/events` | in-process event hub behind `/api/v1/events` |
| `internal/store` | SQLite: devices, backups, runs, stations, groups, API keys, settings |
| `internal/app` | wiring, log ring buffer |
| `web` | embedded web UI (Vite + React + TS + Tailwind, built into `web/dist`) |
| `internal/version` | build metadata |

The speaker protocol client, discovery primitives and telnet client come from `github.com/gesellix/bose-soundtouch` (MIT), used as a Go module.

## Device ports
| Port | Protocol | Used for |
|---|---|---|
| 8090 | HTTP/XML | control API |
| 8080 | WebSocket, subprotocol `gabbo` | events |
| 8091 | UPnP | AVTransport playback of arbitrary URLs |
| 17000 | plain TCP | diagnostic shell, URL migration |
| 22 | SSH | only with `remote_services`, XML migration fallback |
