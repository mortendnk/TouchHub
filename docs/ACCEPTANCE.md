# Acceptance checklist

Status of every Definition of Done from the original project brief (removed after completion, it is in the git history), checked against the real installation (Proxmox LXC 109
at 192.168.178.109, SoundTouch 20 "Esszimmer" 192.168.178.88, SoundTouch 300 "Wohnzimmer" 192.168.178.26) and the
simulated devices of `internal/fakedevice`. ✅ = verified, ⏳ = open, ➖ = not applicable yet.

## Phase 1: Foundation
| Check | How | Status |
|---|---|---|
| Repo layout, Makefile, CI workflow | `server/`, `android/`, `deploy/`, `docs/`, `.github/workflows` | ✅ |
| Fake device: XML 8090, gabbo WS 8080, UPnP 8091, telnet 17000 (open/closed/unsupported), SSH, profiles ST10/20/30/300 | `internal/fakedevice` tests | ✅ |
| `touchhub-cli discover` finds the real speakers | SSDP and subnet scan (mDNS finds nothing on this LAN) | ✅ |
| `touchhub-cli device info 192.168.178.88` shows the ST20 correctly | incl. six resolved community presets | ✅ |
| CI green on GitHub | run for phase 9 (1dee1ac): server (race tests, lint), web and Android green | ✅ |

## Phase 2: Cloud emulation and migration
| Check | How | Status |
|---|---|---|
| Fake box migrated via telnet, SSH and USB, plus revert | `internal/migrate` tests | ✅ |
| Real ST20 moved from no-marge.com to TouchHub | run #1, all five axes OK | ✅ |
| Hardware preset 1 plays radio from the stream proxy | PRESET_1 key, `PLAY_STATE` after 3 s | ✅ |
| swupdate offers nothing without approval | empty `<INDEX>` | ✅ |

## Phase 3: Media, presets, zones, API v1, web UI
| Check | How | Status |
|---|---|---|
| Radio search, presets, groups from the web UI | tested by the owner on ST20 and ST300 | ✅ |
| OpenAPI 3.1 published | `/api/v1/openapi.yaml`, coverage test against the router | ✅ |
| PWA installable | HTTPS via Nginx Proxy Manager, installed on the owner's phone | ✅ |
| Volume can never jump on a tap | drag-only slider (web and app), server step limit, tests | ✅ |

## Phase 4: ST300 and soundbar features
| Check | How | Status |
|---|---|---|
| ST300 migrated | run #2; account re-paired (D26), presets restored from backup #2, preset 1 plays | ✅ |
| TV/HDMI/dialog/CEC controllable from the web UI | dialog, AV sync, bass, treble, center changed and restored on the real ST300; CEC and HDMI written with their current values | ✅ |
| Scene "TV-Modus" works | real ST300 (TV over optical, 2026-11-08 10:01): switched to PRODUCT/TV with dialog mode, volume unchanged at 10, ST20 kept in standby; then restored | ✅ |

## Phase 5: Android app
| Check | How | Status |
|---|---|---|
| Direct mode, server mode, Android integration (§5.3, §5.4) | see android/README.md; unit, Robolectric and screenshot tests | ✅ |
| Release APK built | `assembleRelease`, R8, signed with the local keystore | ✅ |
| App on a real phone against the real server | owner installed the APK and connected by QR code | ✅ |

## Phase 6: Deployment, documentation, hardening
| Check | How | Status |
|---|---|---|
| Fresh LXC ready in under 3 minutes | `time create-lxc.sh` with CTID 199 on the Proxmox host: 2m08s (real), incl. apt install of ffmpeg and avahi | ✅ |
| README quickstart correct | fresh LXC printed URL, mDNS name, web login and API key as documented; same flow used for the login on LXC 109 | ✅ |
| Docker image | CI builds the image and starts it (health check) on every push; published to ghcr.io by the release workflow on a tag | ✅ (CI) |
| Troubleshooting and security section | docs/TROUBLESHOOTING.md | ✅ |
| Backups nightly, restore by CLI | `internal/automation` tests | ✅ |

## Phase 8: Bose app parity and extras
| Check | How | Status |
|---|---|---|
| Speaker settings (clock display, auto-off, AUX name, Wi-Fi, versions) | API tests; on the real ST20 clock on/12 h/40 %, auto-off off and AUX name changed, read back and restored; real ST300 read | ✅ |
| Bluetooth pair, select, forget; hidden on the ST30 Series I | API tests, web UI; pairing mode on the real ST20 (DISCOVERABLE), then standby; forget not run on real speakers | ✅ |
| Recently played, stations of other servers play through TouchHub | API test, owner on the real speakers | ✅ |
| Announcement gong with volume guard | `/speaker` failed on the real ST20 (D41); UPnP with restore on the real ST20 and ST300: gong at volume 8, back to standby or to the radio at volume 10 | ✅ |
| Play everywhere, copy presets | API tests, web UI in the browser | ✅ |
| Quiet hours default 22-07 max 20, enforcement opt-in | unit and API tests | ✅ |
| Clock sync once a day | fake device | ✅ |

## Phase 9: the rest of the Bose app
| Check | How | Status |
|---|---|---|
| Music folder: upload, browse, signed links, delete | library and API tests, web UI in the browser | ✅ |
| DLNA servers | SSDP search and browsing against the real Sonos media server on this LAN, fake server in tests | ✅ |
| Queue: next track on track end, NEXT/PREV, stop | API test with fake speaker, web UI; owner uploaded MP3s on LXC 109, the queue moved on by itself | ✅ |
| TuneIn history entries and presets | API test with fake TuneIn; TuneIn's interface checked live (bigFM s84203); owner played history entries on LXC 109 | ✅ |
| Stereo pair, Wi-Fi, factory reset, firmware approval | API tests against fake ST10/ST20; never run on the real speakers | ✅ (fake only, on purpose) |
| App tab "Musik" | build, lint, unit tests, installed on the owner's phone | ✅ |

## Phase 10: household access, reorganized UI, more functions
| Check | How | Status |
|---|---|---|
| Household access: operate without login, configuration 403, proxy and guest network need login | API test (`TestHouseholdAccess`) | ✅ |
| Reorganized web UI, player bar with volume on every page | in the browser with simulated speakers | ✅ |
| Shuffle, repeat, move playback (incl. radio to a speaker without radio source) | API tests | ✅ |
| Gentle alarm fade-in | scheduler test (4 → 12 → 20 within a minute) | ✅ |
| Start volume, webhooks | API and unit tests | ✅ |
| Android 0.10.0 | lint, unit tests, release build | ✅ |

## Phase 7: SoundTouch 30 Series I
| Check | How | Status |
|---|---|---|
| Firmware checked | `touchhub-cli migrate scan <ip>` | ➖ (device not available yet) |
| Update via swupdate opt-in if below 27.0.6 | checkpoint 3: only with explicit approval, see below | ➖ |
| Migrated | `touchhub-cli migrate start <ip>` | ➖ |

### Procedure for the ST30 Series I (when it arrives)
1. Power it on in the same network. `touchhub-cli devices discover`, then `touchhub-cli migrate scan <ip>`.
2. Firmware 27.0.6 or newer: migrate as usual (web UI or `migrate start`).
3. Older firmware: the migration stops with `firmware_update_required`. **Checkpoint 3**: TouchHub asks before any
   firmware update. After approval, put the matching `.stu` into `/var/lib/touchhub/firmware`, run
   `touchhub-cli firmware approve <device-id> <file.stu>`, trigger the update on the speaker (button combination
   or `touchhub-cli key <device> ...` as documented in DEVICE-NOTES.md), wait until it reports the new version,
   `touchhub-cli firmware revoke <device-id>`, then migrate.
