# Changelog

## v0.14.0 (2026-12-09)

### DNS names instead of fixed IP addresses
- The address speakers are given can be a DNS name, so the router needs no fixed IP: `PUBLIC_URL=http://touchhub.fritz.box:8000` on install or update (install.sh and create-lxc.sh), then migrate the speakers again. The installers suggest the router's name of the machine when it points back at it.
- Verwalten > System shows whether the speakers' address is an IP or a name, checks that a name points at this server and suggests one (`GET /system/address`). TouchHub warns in the log when a configured name points elsewhere.
- Speakers added by DNS name keep their name when discovery finds them by IP; speakers with a new IP address were already found again by device ID.
- README: update procedure for every way of running TouchHub, and the choice between a reserved IP and a DNS name.

## v0.13.1 (2026-12-07)

- The release includes the Android app (signed with the project key), app version 0.13.1.

## v0.13.0 (2026-12-07)

First public release.

### One-line install on Raspberry Pi, Debian and Ubuntu
- `deploy/install.sh`: `curl -fsSL https://raw.githubusercontent.com/mortendnk/TouchHub/main/deploy/install.sh | sudo bash` installs TouchHub as a systemd service on Debian based systems (amd64, arm64, armhf), with checksum and optional signature check; running it again updates and keeps configuration and data. On a full machine the service runs with a read-only system view.
- Releases carry a 32-bit ARM bundle (`touchhub-linux-arm`, GOARM=6) and `install.sh`. CI installs and updates with the script on amd64 and arm64 Ubuntu machines and builds the 32-bit ARM binaries.
- The release has an APK only when the signing key is configured as a repository secret.

### App: player only while the app runs
- App 0.12.6: swiping the app away ends the media notification (the speaker keeps playing); in the background it stays. The volume keys move every speaker that plays along by the same amount, so a group keeps its gaps.

### Rename and Wi-Fi fixes
- Fix: a new speaker name only showed after a restart (the name is read from /info every few minutes); it now shows at once.
- Wi-Fi change in the web UI: a speaker on its network cable keeps Wi-Fi off and does not answer, which ended in a timeout. TouchHub now detects the cable (no SSID on the active interface, also shown in the speaker settings), sends the profile and explains the next step in the dialog: unplug the cable, the speaker should be back on Wi-Fi in about a minute, otherwise plug it in again. A speaker on Wi-Fi that drops the answer while it switches networks counts as sent, not as an error.
- Wi-Fi dialog: the button shows that it is working (it can take up to 40 seconds). Buttons marked busy are now really disabled. On the owner's ST20 the profile sent over the cable was not taken (Wi-Fi light kept blinking without cable), so the dialog now points to the app's setup through the speaker's own network for cabled speakers.
- Wi-Fi change over the cable is no longer offered: on the ST20 and the ST30 the profile was not taken. The server answers 409 for a cabled speaker, the web dialog shows the steps for the app's setup through the speaker's own network instead of the form, and the speaker settings show "Kabel (LAN)" as network.
- Wi-Fi setup steps (web and app): unplug the network cable first, the speaker does not enter setup mode with it (Bose support). The app explains a missed setup network instead of "failed to connect". App 0.12.3.
- App 0.12.4: Wi-Fi setup sends to the speaker over the Wi-Fi network even though the setup network has no internet (Android used mobile data and missed the speaker). A request that arrived but got no answer because the speaker left its setup network counts as sent.
- App 0.12.5: Wi-Fi setup finds the speaker as the gateway of its setup network instead of the fixed 192.0.2.1 (the SoundTouch 30 first generation uses 192.168.1.1; found by the owner), with both addresses as fallback. Web and app mention the Bose setup page in a browser as a way without the app.

### Own volumes, steadier app connection
- Moving playback or adding a speaker no longer copies the volume of the first speaker: every speaker keeps its own level. Only the maximum and quiet hours apply, set before playback and checked again for two seconds after it started (a speaker in standby can ignore a volume set before it wakes). This removes the short loud moment followed by a jump.
- App 0.12.2: a dropped live connection to the server (Wi-Fi power saving, app in the background) is reconnected quietly up to three times before the app reports the server as away and controls the speakers directly; while away it tries the server again every 5 seconds instead of 15.

### Speakers in the player, volume of all rooms
- Player bar (web) and mini player (app): the speaker menu has a tick per speaker. Tick a second speaker and both play (multiroom zone); remove the tick of the first and only the second keeps playing. Tapping a name still switches the speaker that is controlled. New endpoint `POST /devices/{id}/speakers`.
- Räume: a volume slider per speaker plus "Alle", which moves every speaker by the same amount and keeps the gaps set by hand.
- Removed from the interface: scenes (web card, app section, scenes widget, TV mode shortcut), the multiroom card and the handoff dialog on Hören (both done by the speaker menu now), the speaker choice in Musik and Radio (the mini player chooses). The scenes API stays for automations.
- A station played over UPnP (speaker without radio source) shows its name instead of the stream address.
- App 0.12.0.
- Fix: removing the tick of the speaker that plays TV, AUX or Bluetooth failed and had already taken the other speaker out of the zone. Everything is now checked before anything changes; an input stays on the speaker it reaches, which keeps sending to the others at volume 0 and gets its volume back when it is ticked again or the zone ends. App 0.12.1.
- Fix: the media notification, the quick settings tile and the widget showed "PRODUCT" for the TV input; they now name sources like the app (TV, Bluetooth, DLNA, ...).

### App in the web UI's look, fixes
- Fix: switching quiet hours off in the app failed with "invalid quiet hours" (the app left out fields equal to their defaults); the app now always sends them and the server keeps omitted fields.
- App 0.11.0: TouchHub colors by default (wallpaper colors stay optional), mini player with speaker choice, transport and drag-only volume above the navigation like the web player bar, speaker choice in Radio and Musik, short tab labels (Hören, Radio, Musik, Räume, Verwalten), bass card instead of a second volume card.
- Web: play button in proportion, gear and handoff in the card corner so nothing leaves the screen on a phone; language, theme and login behind a menu on small screens.

### Phase 10: household access, reorganized UI, more functions
- Household access: on the home network everybody can listen and operate without login; configuration stays with the admin. Guest networks and requests through a reverse proxy need the login. Configurable under Verwalten > Zugang.
- Web UI reorganized: Hören, Musik, Räume, Verwalten (tabs), speaker settings on their own page behind the gear icon, player bar with volume on every page (also in Musik).
- Volume per speaker in groups and zones, shuffle and repeat for the music queue, move playback to another speaker (also radio to speakers without internet radio source), filter in the music folder.
- Gentle alarms (fade in) and sleep timers that fade out; start volume per speaker when switched on at the device.
- Outgoing webhooks for power, source, track, volume and online changes, with a test button.
- Android 0.10.0: move playback, shuffle and repeat, start volume, gentle alarms.
- Research of the Bose app, the local API and community projects recorded in D45.

### Finalization
- CI builds the Docker image and starts it once (health check) on every push.
- SECURITY.md for the public repository; README Docker steps.
- PROJECT_BRIEF.md removed: all phases are done; the brief stays in the git history.
- Acceptance: queue, recently played with TuneIn and the app's music tab confirmed by the owner on LXC 109.

### Phase 9: the rest of the Bose app
- Music library: TouchHub music folder with upload, DLNA media servers of the network, play a folder or from a track as queue, NEXT/PREV move the queue (API, CLI, new web section "Musik", app tab "Musik").
- Announcements now play over UPnP and restore the previous state on every speaker; `POST /announce` for several speakers (doorbell). `/speaker` is never used (it took a real ST20 offline).
- TuneIn stations from old presets and the history play again (via TuneIn's public interface and the stream proxy).
- Stereo pair for two SoundTouch 10, ST300 accessory state, Wi-Fi change, factory reset with backup and name confirmation, firmware approval in the web UI (confirmation word, revocable).
- CLI finds speakers by part of their name ("Esszimmer").
- Fix: the play/pause button failed with "invalid key value: PLAY_PAUSE"; the server now sends PLAY or PAUSE depending on the state (tested on the real ST20).
- Announcements and queues detect the end of a track also when the speaker keeps reporting PLAY_STATE (real ST300), and the announcement volume is set again after the speaker woke up.
- Real-device tests: clock display, 12/24 h, brightness, auto-off, AUX name and Bluetooth pairing mode on the ST20, all restored.

### Phase 8: Bose app parity and extras
- Speaker settings: display clock (on/off, 12/24 h, brightness, set time), auto-off, AUX input name, Wi-Fi and firmware details (API, CLI `settings`, web UI, app).
- Bluetooth: pairing mode, switch to Bluetooth, forget paired devices; only offered on speakers with Bluetooth (not the ST30 Series I).
- Recently played with one-tap replay; stations from other servers play through TouchHub.
- Announcements: built-in gong or any http URL over the current content (`/devices/{id}/notify`, usable as doorbell webhook).
- Play everywhere (all online speakers join one), copy all presets to other speakers.
- Quiet hours: lower maximum volume at night for everything TouchHub sets, on by default (22:00-07:00, max 20), optional enforcement for the speaker's own buttons.
- TouchHub sets the clock of speakers with a display once a day (the Bose cloud used to).
- Fix: fake device reboots no longer race (CI), longer Gradle wrapper download timeout.
- Docs: GET endpoints that are actions on SoundTouch firmware (DEVICE-NOTES), D36-D40.

### Phase 7: SoundTouch 30 Series I, acceptance
- Acceptance checklist (`docs/ACCEPTANCE.md`) against the real installation; fresh LXC ready in 2m08s.
- Procedure for the ST30 Series I documented (firmware check, opt-in swupdate only after explicit approval, migration); the device is not available yet.
- Captured device data in the fake device testdata no longer contains the Wi-Fi name, serial numbers, MAC addresses or account IDs.

### Phase 6: Deployment, documentation, hardening
- Installer prints a first web password (`touchhub-cli password --generate --if-unset`), writes the host time zone and volume limits into the config, installs without recommended packages, verifies keyless sigstore signatures, picks the bundle for the host architecture.
- `touchhub-cli update` installs a release (checksum verified) or a local bundle and restarts the service.
- systemd unit without capabilities, UMask 0027, file limits.
- Docker: distroless image with separate static ffmpeg, compose file with host networking.
- Release workflow: linux amd64/arm64 bundles, checksums, sigstore signatures, Android APK, container image on ghcr.io.
- Optional Prometheus `/metrics`; HTTP header and idle timeouts.
- README quickstart, troubleshooting (updates, backups and restore, password, monitoring, nesting warning), migration lessons from the real ST20 and ST300.

### Phase 5: Android app
- Kotlin/Compose app (`android/`) with direct mode (speakers' own API, SSDP/mDNS discovery, zones, UPnP playback) and server mode (live events), automatic fallback to direct control when the server is away.
- Speakers, radio, scenes/groups/alarms and manage screens; onboarding by mDNS and QR code; Wi-Fi setup of new speakers; play files from the phone.
- Media3 session (notification, lock screen, headset, volume keys, Wear, Android Auto browsing and voice search), Glance widgets (now playing, presets, scenes), quick settings tile, app shortcuts and an Assistant App Action, share target.
- Material You, edge-to-edge, predictive back, list-detail layout on tablets, German and English.
- Tests: parser and API client tests, Robolectric UI tests (including the volume slider safety rule) and Roborazzi screenshots; lint clean; R8 release build, signed with a local keystore.
- Server: sleep timers and alarms (`/timers`), nightly and on-demand system backups with `touchhub-cli system restore`, `time_zone` setting.
- Web UI: alarms and sleep timer card, QR code to connect the app.

### Phase 4: ST300 migration and soundbar features
- Real ST300 migrated (telnet, backup #2), internet radio plays through TouchHub.
- Migration pairs with TouchHub's own account even if the speaker still reports a foreign one, then waits for the account sync before writing presets. New `migrate presets` / `POST /migration/presets` restores the presets of a backup re-pointed at TouchHub.
- Soundbar settings for the ST300: dialog mode, AV sync, bass/treble, center/rear levels, HDMI-CEC mode, HDMI button assignment (API, CLI, web UI card), each change read back from the device.
- Scenes with per-device actions, "TV-Modus" template (TV speaker on TV with dialog mode, others standby), run from the web UI, CLI or as webhook.

### Phase 3: Media, presets, zones, API v1, web UI
- Device manager: one gabbo WebSocket per speaker as change trigger, normalized live state, polling fallback, discovery every 60 s with IP change detection (configurable under `discovery`).
- API v1: device control (volume, bass, keys, power, source, name), hardware presets, play station, radio-browser search, stations (app presets, favorites, custom streams, cached logos), multiroom groups (persistent, auto re-forming), backups, health, logs, per-client API keys, admin password login, `/api/v1/events` WebSocket. OpenAPI 3.1 at `/api/v1/openapi.yaml`, checked against the router by a test.
- Stream proxy reads ICY `StreamTitle` and exposes it in now playing.
- Web UI (German default, English): control page with now playing, volume/bass, sources, preset tiles, radio search and favorites, groups; manage page with devices, migration wizard, backups, custom streams, API keys, password, logs. Light/dark theme, PWA manifest and service worker.
- Volume safety: the web UI slider only moves when its knob is dragged (a tap on the track used to jump there, which set a speaker to almost 100 % on a phone), plus -/+ step buttons. The server caps each raise to `safety.max_volume_step` (default 20) and all volumes to `safety.max_volume`, and logs every control action with its sender.
- Radio on speakers without an internet radio source (not migrated yet, e.g. the ST300) plays through UPnP; storing such a station on a preset gives a clear error.
- "Install as app" button (Chrome/Edge) and install hints for iOS and plain HTTP.
- CLI: `devices`, `volume`, `bass`, `key`, `power`, `source`, `rename`, `play`, `preset`, `radio search`, `station`, `group`, `system` via the API (local server found automatically).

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
