# Decisions

Decisions taken during implementation that the original project brief (removed after completion, see git history) left open. Newest last.

## D1: Go module path `github.com/mortendnk/touchhub/server`
The brief uses `<owner>` as a placeholder. The repository is `github.com/mortendnk/TouchHub` (renamed from `touchhub`; the stand-in `mdegn` was replaced in phase 3). The module path stays lowercase, see D46.

## D2: gesellix/bose-soundtouch pinned to a main-branch commit
The latest tag (v0.138.1) does not yet contain `discovery.ScanSubnets`, which TouchHub uses for the subnet scan fallback when multicast is blocked. We pin `v0.138.2-0.20261101222410-95f693b48632` and move to the next tag once it is released. No fork is needed so far.

## D3: Own fake device instead of upstream `fakespeaker`
Upstream ships `pkg/service/testing/fakespeaker` (HTTP and a read-only telnet stub). TouchHub needs WebSocket events, UPnP AVTransport, telnet write commands with reboot semantics, single-session enforcement, error variants and model profiles, so `internal/fakedevice` is a separate implementation. Its responses are modelled on XML captured read-only from the real ST20 and ST300 (`internal/fakedevice/testdata/*-real`).

## D4: CLI framework urfave/cli v2
Already part of the dependency graph through gesellix, so no extra dependency.

## D5: Discovery strategy
SSDP and mDNS via gesellix, plus an optional subnet scan (`--scan`, `--subnet`) and manual hosts. Every candidate is confirmed by `GET /info` and deduplicated by device ID. On the reference LAN only SSDP and the subnet scan found the devices; mDNS returned nothing, so the scan is a first-class fallback.

## D6: Telnet simulation semantics
`sys configuration <field> <url>` changes the runtime value and the persisted file; `envswitch boseurls set <marge> <swupdate>` changes only the persisted layer; `sys reboot` activates the persisted layer. This matches the behaviour documented by gesellix and is what the migration engine will verify against.

## D7: Local git workflow
There is no remote yet. Each phase is developed on a `phase-N` branch and squash-merged into `main` locally with a Conventional Commit message, mirroring the PR flow. Pushing to a remote and real PRs start once the repository is published.

## D8: Race detector only in CI
The development machine is Windows without a C toolchain, so `go test -race` runs in CI (Linux) only. Local runs use `go test`.

## D9: Cloud emulation reuses gesellix handlers
`internal/cloudemu` mounts the speaker-facing marge, BMX, orion, customer, oauth and event routes of `gesellix/bose-soundtouch/pkg/service/handlers` on a chi router. Their state lives in a file datastore under `<data_dir>/cloud` ("cloud mirror"); TouchHub's own state (devices, backups, runs, stations, settings) is in SQLite. The admin UI, setup and management routes of soundtouch-service are not mounted. swupdate and the stats sink are TouchHub's own code.

## D10: Own migration engine on top of gesellix primitives
`setup.Manager.MigrateSpeaker` requires the gesellix datastore readiness checks and its SSH client hard-codes port 22, which makes it untestable against the fake device. TouchHub therefore implements the orchestration itself (scan, backup, apply, reboot, five-axis verify, revert) using the gesellix telnet client, the same telnet command sequence and reply validation, and a small SSH client with the same legacy algorithm set but a configurable port. A `Port` field for gesellix `pkg/ssh` would be a good upstream patch.

## D11: Telnet layer model (also in the fake device)
`sys configuration` changes only the runtime layer; `envswitch boseurls set` commits the whole runtime layer to a persistence layer that wins over the XML file at boot. This follows the gesellix telnet command reference. D6 is superseded.

## D12: Telnet session retry
The shell accepts one session and drops a new connection while the previous one is still being torn down. Opening a session retries up to four times with 700 ms pauses.

## D13: swupdate index
Default answer is an empty `<INDEX>`, so no device ever starts an update by itself (even one below 27.0.6). With an explicit approval the index lists the device's product IDs (taken from Bose's captured index) with the local `.stu`, served under a random token. The CRC is CRC32 (IEEE) of the file; whether the firmware validates it this way is unverified and will be checked at checkpoint 3 before any real update.

## D14: Radio verification
The radio axis plays preset 1. If slot 1 is empty, a test station (Deutschlandfunk, changeable via setting `migration.test_stream`) is stored there; occupied slots are never overwritten. A speaker that was in standby is returned to standby.

## D15: Minimal API v1 and LXC script pulled forward
To migrate the real ST20 onto the LXC (checkpoint 1 answer: "LXC first"), the migration endpoints of API v1 (`/api/v1/migration/{scan,start,verify,revert}`, API key auth) and `deploy/proxmox/create-lxc.sh` were built before phase 3 and 6. The CLI gained `--api/--api-key` so migrations run on the server that owns the data. The rest of API v1 and the deployment polish follow in their phases.

## D16: LXC bundle install without GitHub release
`create-lxc.sh` accepts `TOUCHHUB_BUNDLE=/path/touchhub-linux-amd64.tar.gz` (checksum file next to it is verified) in addition to downloading a release. The systemd unit omits namespace based hardening because it fails (226/NAMESPACE) in unprivileged containers without nesting.

## D17: Device manager
One goroutine per known device. The gabbo WebSocket (gesellix `WebSocketClient`, with its own reconnect) is only used as a trigger: any message schedules a state refresh (150 ms settle time) that reads now playing, volume, bass, presets and zone over HTTP. A 30 s poll covers devices whose WebSocket is down; `/info`, sources and the port probe are re-read every 5 minutes. The manager publishes one normalized `device.state` snapshot per change. Parsing every gabbo event type into deltas was not worth the extra code and edge cases. Discovery (SSDP + mDNS, configurable, can be disabled) runs every 60 s and updates addresses by device ID.

## D18: Hand-written OpenAPI 3.1
The brief suggests generating the spec (for example with oapi-codegen). Its 3.1 support is incomplete, and generated server stubs would replace the chi handlers that already exist. The spec is therefore written by hand in `internal/api/openapi.yaml`, embedded and served at `/api/v1/openapi.yaml`. `TestOpenAPICoversRoutes` fails if a route is missing from the spec or the spec documents a route that does not exist. `docs/API.md` points to it.

## D19: Web UI authentication
All of `/api/v1` needs authentication, reads included (the speakers' own ports stay unauthenticated, see TROUBLESHOOTING.md). Three ways: the admin API key (plain in settings, shown by `touchhub-cli apikey`), per-client keys (stored as SHA-256, shown once, revocable) and a session cookie for the web UI. The first admin password can only be set with the admin API key, so nobody else on the LAN can claim a fresh installation. Sessions are HMAC-signed cookies (30 days, `HttpOnly`, `SameSite=Strict`); changing the password rotates the HMAC secret and ends all sessions. Cookie-authenticated writes with a foreign `Origin` are rejected.

## D20: Web UI stack and design tokens
Vite + React + TypeScript + Tailwind as the brief asks, without a router library (four routes, history API) and with lucide icons as the only runtime dependency besides React. No web fonts: system font stack, nothing is loaded from the internet. Colors, radii, spacing and type sizes live in `server/web/src/design/tokens.json`; the Android app takes the same values. German is the default UI language, English is switchable and remembered in the browser.

## D21: PWA needs a secure context
Service workers and installation require HTTPS or `localhost`. Speakers must keep talking plain HTTP (they cannot validate our certificates), so touchhubd itself stays on HTTP. To install the PWA on phones, put TouchHub behind a reverse proxy with a valid certificate (for example `https://touchhub.home.example`) and open the UI there; speakers keep using `public_url`. Without HTTPS the UI works fully in the browser, it just cannot be installed or cached offline.

## D22: ICY titles from the stream proxy
The stream proxy always asks the station for in-band metadata, records the current `StreamTitle` per station and strips the metadata again if the speaker did not ask for it. Speakers with a display show what they parse themselves; TouchHub adds `stream_title` to now playing, so the web UI and the app can show the song for every speaker.

## D23: App presets and groups
"Unlimited app presets" are the stored stations with the favorite flag; any of them can be put on a hardware slot. Multiroom groups are stored in SQLite (master + members, `persistent` flag). A keeper re-forms persistent groups that the user activated, checking every 30 s and trying at most once per minute and group, after a speaker reboot or Wi-Fi loss.

## D24: Volume safety
A tap on a native range input makes it jump to the tapped position; on a phone this set a real speaker to almost 100 % at night. The slider is now a custom control that only follows a drag of its knob, relative to where the drag started, with `touch-action: pan-y` on the track so scrolling never changes it; -/+ buttons step by 2. Independent of any client, the API caps every set to `safety.max_volume` (default 100) and every raise to `safety.max_volume_step` above the current level (default 20, `0` disables), and logs each control request with remote address and user agent. Lowering is never limited.

## D25: Radio without an internet radio source
`LOCAL_INTERNET_RADIO` is one of the sources the cloud account provides; a speaker that still points at the dead Bose cloud (the ST300 before its migration) does not list it and answers "invalid source". Playing a station then falls back to UPnP AVTransport with the stream proxy URL, which needs no cloud. Hardware presets need the content item, so storing a station on such a speaker is refused with a hint to migrate it.

## D26: Pairing must use TouchHub's account
After the reboot the real ST300 still reported its Bose account (`1000001`), which the old pairing check accepted. The speaker then asked TouchHub for that account, got nothing, dropped the ID and never received the cloud sources (no `LOCAL_INTERNET_RADIO`, presets answered `INVALID_SOURCE`). Pairing now counts as done only with TouchHub's own account ID; any other ID is replaced. A freshly paired speaker loads the account's presets from the cloud and overwrote the re-pointed ones, so the migration waits `PairSettle` (8 s) after pairing before writing presets, and `touchhub-cli migrate presets` (`POST /api/v1/migration/presets`) restores the presets of a backup with radio re-pointed at TouchHub.

## D27: Soundbar settings without a published value list
The ST300 endpoints for dialog mode (`/audiodspcontrols`, modes listed by the device), tone and level controls (ranges and steps reported by the device) are self-describing. CEC (`/productcechdmicontrol`, the real device reports `CEC_MODE_ALTERNATE`) and the HDMI button assignment (`/producthdmiassignmentcontrols`, `HDMI_IN_BUTTON_NONE`) have no documented value list. TouchHub offers `CEC_MODE_ON`, `CEC_MODE_OFF` and `CEC_MODE_ALTERNATE` plus whatever the device currently reports, accepts only values of the same shape and reads every change back; if the device keeps its old value the API answers 502 instead of pretending success.

## D28: Scenes
A scene is a list of per-device actions (power, volume, station, preset, source, audio mode), stored in SQLite and run sequentially; one failing device does not stop the others. Volume is set before content starts and is capped by `safety.max_volume` (the per-request step limit does not apply, a scene is a deliberate setting). `POST /scenes/tv-mode` creates "TV-Modus" from the current devices: every speaker with a TV input switches to `PRODUCT/TV` with dialog mode, all others go to standby. `POST /scenes/{id}/run` with an API key doubles as webhook. Timers and MQTT come later.

## D29: Android app structure
Kotlin with Compose and Material 3 as the brief asks; Gradle 8.14, AGP 8.13, Kotlin 2.2, compileSdk and targetSdk 36 (newer AndroidX releases already require API 37 and AGP 9, which were too fresh to rely on). The brief lists `:feature:*` modules; the features live as packages in `:app` instead, because they share one `SpeakerRepository` and the extra module boilerplate bought nothing. `:core:model`, `:core:network` and `:core:device` are plain JVM modules, so their tests run without Android. One repository serves UI, widgets, tile and media session: it follows the server's event stream and switches to polling the speakers directly (8090) when the server does not answer, retrying the server every 15 s. Server-only features (radio search, scenes, groups, alarms) are greyed out with a hint in that case.

## D30: Media session without local playback
The app never plays audio itself. A Media3 `MediaLibraryService` exposes a `SimpleBasePlayer` that mirrors the selected speaker (`DeviceInfo.PLAYBACK_TYPE_REMOTE`), so notification, lock screen, headset buttons, Wear OS, the system volume keys and Android Auto all act on the speaker. Volume keys step by 2; the direct-mode safety limits from D24 apply.

## D31: Timers and backups on the server
Sleep timers and alarms are stored in SQLite and fired by a scheduler every 15 s in the configured `time_zone` (an alarm rings once per day within 10 minutes of its time, so a short outage does not skip it). Without a server the app schedules sleep timers itself with WorkManager. The server writes a nightly tar.gz (03:30) of a `VACUUM INTO` copy of the database, the device backups and the cloud mirror to `<data_dir>/system-backups`, keeps seven, and `touchhub-cli system restore` brings one back while touchhubd is stopped.

## D32: App setup by QR code
The web UI creates a client API key named after the date and shows `touchhub://setup?url=<origin>&key=<key>` as QR code (generated in the browser with `qrcode-generator`, MIT). The app scans it with `zxing-android-embedded` (Apache 2.0, no Google Play Services) so the app stays F-Droid compatible.

## D33: Installer prints a first password
The brief asks the installer to print a first admin password. `create-lxc.sh` runs `touchhub-cli password --generate --if-unset`, so a fresh container has a random web password (16 characters, readable alphabet) and a rerun never replaces a password the user changed. The setup-with-API-key flow (D19) stays for installations without the script (Docker, source).

## D34: Release artifacts and signatures
Tags build linux/amd64 and linux/arm64 bundles (`touchhub-linux-<arch>.tar.gz`, `.sha256`) and sign them keyless with sigstore (`.sigstore.json`, identity = this repository's workflow). `create-lxc.sh` and `touchhub-cli update` verify the checksum always and the signature when `cosign` is installed. No signing key has to be kept anywhere. The Android APK is signed when the repository secrets `ANDROID_KEYSTORE_BASE64` and `ANDROID_KEYSTORE_PASSWORD` exist, otherwise it is published unsigned.

## D35: Container image
`deploy/docker/Dockerfile` builds a distroless (static, nonroot) image; ffmpeg comes as a separate static binary from `mwader/static-ffmpeg`, so it runs as its own process and nothing GPL is linked into touchhubd. Host networking is required for discovery and speaker callbacks.

## D36: Quiet hours on by default
After a phone at night set a speaker close to 100 % (fixed in phase 3), every volume TouchHub sets passes one guard (`internal/safety`): the configured maximum, the step limit and quiet hours. Quiet hours start enabled, 22:00 to 07:00 with a maximum of 20, and cover web, app, CLI, alarms, scenes, group volume and announcements. They can be changed or switched off under Verwalten. Turning down changes made on the speaker itself (buttons, remote, other apps) is opt-in ("enforce"), because it acts on the device without a TouchHub command.

## D37: Features follow the device, not the model name
Bluetooth controls appear only when the speaker lists a `BLUETOOTH` source; the SoundTouch 30 Series I has none, so it gets no Bluetooth card. The clock card needs the `clockDisplay` capability, announcements need the `NOTIFICATION` source on an `sm2` module (ST10, ST20/ST30 Series III, ST300). Anything a model does not report stays hidden in web UI and app and is refused by the API with 400.

## D38: Announcements use the speaker's own notification channel (superseded by D41)
`POST /devices/{id}/notify` sends `/speaker` (play_info) with either a plain http URL or TouchHub's built-in gong (`/media/chime.wav`, synthesized in code, no third-party audio). The speaker plays it over the current content and resumes afterwards. No text-to-speech: that would need a cloud service. The volume passes the safety guard like every other volume.

## D39: TouchHub sets the speaker clocks
The Bose cloud used to keep the clock of speakers with a display in sync; without it the ST20 reported `utcSyncTime=0`. The device manager sets the clock (`/clockTime`, UTC seconds) once a day for speakers with a clock display. The speaker keeps its own time zone setting.

## D40: Bose app features left out on purpose (revised by D42)
- Music library (DLNA): needed the discontinued SoundTouch Music Server on a PC; both speakers report no media server. Local files play through the app (UPnP) instead.
- Stereo pair (ST10 only) and the ST300 accessory pairing (bass module, rear speakers): no such hardware here to test against; the state is shown read-only.
- Changing the Wi-Fi of a configured speaker: a typo takes the speaker off the network for good. Wi-Fi setup of new speakers in AP mode is in the app.
- Factory reset, firmware updates from the app, ADAPTiQ and universal remote setup: done on the device itself; firmware only through checkpoint 3.
- Spotify, Amazon Music, Deezer, Pandora, iHeart, SiriusXM, TuneIn accounts: they ran through the Bose cloud and cannot be emulated without the services' own partner access. Spotify Connect keeps working on the speakers directly.

## D41: Announcements over UPnP with state restore
The speakers' `/speaker` endpoint needs a genuine Bose developer `app_key`. Without one the real ST20 let the request hang for 40 s and then dropped off the network until it was power cycled. TouchHub therefore never calls `/speaker`. An announcement saves the speaker's now playing and volume, plays the clip over UPnP (gong as MP3 made with ffmpeg once, WAV as fallback, or any http URL), waits until the clip ends (at most 90 s) and restores: standby, the AUX/Bluetooth/TV source, or the previous content item, then the volume. This works on every model. A running queue ends, it cannot be resumed. `POST /announce` does this on several speakers at once (doorbell webhook).

## D42: The left-out features after all
On request the features of D40 were built, each with a safeguard:
- Music library: a folder on the server (`library.dir`, upload through web UI and CLI) plus the DLNA servers of the network (SSDP search, ContentDirectory browsing). Speakers fetch local files through signed links (HMAC, key in the database) so the folder is not open to the LAN. A queue plays folder after folder track by track: TouchHub watches the speaker and starts the next track when it reports the end; NEXT/PREV keys move the queue.
- TuneIn: old TuneIn presets and history entries play again. TouchHub asks TuneIn's public OPML interface for the stream when such a station is played (can be switched off with `media.tunein_disabled`) and plays it through its stream proxy.
- Stereo pair for two SoundTouch 10 (`/addGroup` with LEFT/RIGHT roles), tested against fake ST10s only.
- ST300 accessories: connection state of bass module and rear speakers is shown; pairing is a button on the accessory, there is no API for it.
- Wi-Fi of a configured speaker: `confirm` is required; the speaker keeps its other networks.
- Factory reset: the request must carry the speaker's exact name; TouchHub stores a backup first and refuses to reset if that fails.
- Firmware approval in the web UI: one device, one file, confirmation word `UPDATE`; revocable. Checkpoint 3 stays: nothing is approved without the owner.
- Still impossible: ADAPTiQ and universal remote setup (no API, done with the remote and the ADAPTiQ headset), Amazon Music, Deezer, Pandora, iHeart, SiriusXM (need the services' partner access through the Bose cloud). Spotify Connect keeps working on the speakers directly.

## D43: Household access without login
In a home where only trusted people are on the main network and guests use a guest network, an account for every listener is in the way. TouchHub therefore knows two roles: **admin** (password session or API key) and **household** (no login). Household access is on by default for the server's own private subnets (the server's interfaces, e.g. 192.168.178.0/24); a FRITZ!Box guest network (192.168.179.x) is a different subnet and stays out. The admin can switch it off or list the trusted networks under Verwalten > Zugang. Requests that carry `X-Forwarded-For`, `X-Real-IP` or `Forwarded` never get household access: behind a reverse proxy the address is the proxy's and the real client may be on the internet. The household may listen and operate (playback, volume within the safety rules, presets, radio, favourites, music library, groups, scenes, alarms, sleep timers, announcements, Bluetooth pairing); everything that changes configuration is admin only (46 routes, marked with `s.admin` in the router and checked by a test).

## D44: Web UI structure
The web UI is organised by what people do, not by API area: **Hören** (one speaker: now playing, presets, radio, recently played), **Musik** (library and queue), **Räume** (volume of all speakers, groups and play everywhere, alarms and sleep timers, announcements; scenes left with D47), **Verwalten** (admin only; tabs Lautsprecher, Zugang, System). Settings of a speaker moved from the long control page to their own page behind the gear icon (sound, soundbar, Bluetooth, display and power, start volume, inputs, stereo pair, maintenance). A player bar at the bottom of every page shows the current speaker with transport and a drag-only volume slider; the speaker chosen there is shared by all pages and remembered in the browser.

## D45: Ideas taken from the Bose app and other projects
After researching the Bose app, the local API and community projects (SoundTouchPlus, SoundCork, Überböse, SoundTouch Reborn, Bose-SoundTouch-Hybrid, Better ST, Music Assistant, openHAB, ioBroker; see the research notes in the git history of this change), these were added: volume per speaker inside a group or zone (Bose app), shuffle and repeat for the music queue, moving playback to another speaker (SoundTouchPlus "play handoff"), gentle alarms that fade in and sleep timers that fade out, a start volume per speaker applied when it is switched on at the device (SoundTouch Reborn), outgoing webhooks for power, source, track, volume and online changes (Home Assistant, Node-RED), a filter in the music folder. Left out on purpose: text on the ST20 display (no known API), balance (`POST /balance` hangs the speaker), 12 presets by double press (needs software on the speaker), streaming service accounts (partner access).

## D46: "TouchHub" as name, lowercase identifiers stay
The project, repository (`github.com/mortendnk/TouchHub`), documentation and user interface are written "TouchHub". Technical identifiers stay lowercase, because changing them would break running installations or is not allowed: the Android application ID `io.github.mortendnk.touchhub` (a new ID is a different app, updates would stop), the binaries `touchhubd` and `touchhub-cli`, the Linux user `touchhub` and the paths `/var/lib/touchhub` and `/etc/touchhub` (an update of LXC 109 keeps them), the container image `ghcr.io/mortendnk/touchhub` (registries require lowercase), the Go module path `github.com/mortendnk/touchhub/server` (GitHub resolves either case; lowercase is the Go convention), the `TOUCHHUB_*` environment variables, the `touchhub://` setup links and the mDNS service `_touchhub._tcp`.

## D47: Speakers are chosen in the player, scenes leave the interface
Where a track plays is chosen with ticks in the speaker menu of the player bar (web) and the mini player (app), like the speaker picker of the Bose app. `POST /devices/{id}/speakers` takes the full list of speakers that should play: new ones join the zone of the leading speaker (never louder than it), missing ones are removed; if the leading speaker is missing, the zone ends, the playback moves to the first speaker named (same code path as the handoff, so queues and radio on speakers without radio source work) and the zone is built around it. Every speaker keeps its own volume when it joins or takes over (owner's wish, a copied level arrived late on speakers waking from standby and caused a loud moment); only maximum and quiet hours cap it, before and for two seconds after the start. Tapping a name only changes the controlled speaker, so the two meanings stay apart. Räume gets one slider per speaker and an "Alle" slider that adds the same difference to every speaker; the levels at the start of a move are kept for two seconds so clamping at 0 or 100 does not lose the gaps. Scenes were rarely needed next to groups, alarms and the new speaker menu and are removed from web and app (with the scenes widget and the TV mode shortcut); the server keeps the scenes API for Home Assistant and other automations. The multiroom card and the handoff dialog on Hören, and the speaker choice in Musik and Radio, are gone because the player covers them. An input (TV on the ST300, AUX, Bluetooth) can only be sent by the speaker it is connected to, so removing the tick of that speaker keeps it as the silent leader of the zone: volume 0, remembered level, marked `leader_silent` and not listed as playing; ticking it again or the end of the zone (dissolved, standby, other source) gives the level back.

## D48: One-line install outside Proxmox
Besides the LXC script, `deploy/install.sh` installs TouchHub directly on Debian based systems with systemd: Raspberry Pi OS (32 and 64 bit), Debian and Ubuntu. It mirrors what `create-lxc.sh` does inside the container (packages, user `touchhub`, binaries in `/usr/local/bin`, config in `/etc/touchhub`, data in `/var/lib/touchhub`, avahi service, health check, API key and first web login) and updates in place when run again. Release files keep Go's architecture names (`amd64`, `arm64`, `arm`) so `touchhub-cli update` finds its own file; `arm` is built with GOARM=6 and therefore also runs on a Pi Zero or Pi 1. Outside a container the service gets namespace hardening (`ProtectSystem=strict` with `/var/lib/touchhub` writable, private /tmp, protected kernel settings); inside a container it stays without, as in D16. The script is tested in CI on amd64 and arm64 Ubuntu machines, fresh and as update. Other distributions (Fedora, Arch) are left to Docker or a source build.

## D49: DNS names for server and speakers
Suggested by a user: no router setting should be needed. Speakers were already found again after an IP change (discovery matches the device ID and updates the address). The server's address is written into the speakers at migration, so `public_url` may now be a DNS name from the router (FRITZ!Box `<host>.fritz.box`, others `.lan`/`.home`); the speakers resolved the Bose cloud by name, so they use DNS. `.local` (mDNS) names are not suggested: the speaker firmware is not known to resolve them. The name is opt-in (`PUBLIC_URL` on install or update, then migrate again) and never switched automatically, because already migrated speakers keep the address they were given and presets point at it. `GET /system/address` and the installers suggest a name only when its reverse and forward lookups agree with the machine's address. Not yet tried on a real speaker.

