# Migration

TouchHub migrates a speaker by changing exactly four values: the cloud URLs the firmware reads at boot. Nothing else on the speaker is modified, no firmware is touched, and every step can be undone.

| Field | TouchHub value |
|---|---|
| `margeServerUrl` | `http://<hub>:8000` |
| `bmxRegistryUrl` | `http://<hub>:8000/bmx/registry/v1/services` |
| `swUpdateUrl` | `http://<hub>:8000/updates/soundtouch` |
| `statsServerUrl` | `http://<hub>:8000` |

The layout is identical to gesellix AfterTouch, so speakers can move between the two.

## Flow
1. **Scan** (read-only): model, firmware, the four URLs (via telnet `getpdo` or the XML over SSH), open ports, available methods.
2. **Firmware check**: below 27.0.6 the run stops with `firmware_update_required`. An update is only ever offered after `touchhub-cli firmware approve <device> <file.stu>`.
3. **Backup**: every readable endpoint (info, presets, sources, zone, bass, DSP, ...) plus the URL set and, over SSH, the original XML. Stored in SQLite and in `backups/<deviceID>/<timestamp>/`.
4. **Method**, chosen automatically:
   - **telnet 17000**: four `sys configuration <field> <url>` commands (runtime layer), then `envswitch boseurls set <marge> <swupdate>` (commits the whole runtime layer to the persistence layer), then read back with `getpdo`. Every reply is validated; the sequence stops at the first unexpected answer.
   - **SSH**: `SoundTouchSdkPrivateCfg.xml` is copied to `.original` once, the four elements are replaced (all other bytes untouched), the file is read back. If telnet is also reachable the runtime layer is re-synced, because an envswitch layer overrides the XML at boot.
   - **USB**: neither is reachable. The run stops with `needs_usb` and the stick steps (see below). After the stick is in and the speaker was power cycled, the same command continues via SSH.
5. **Reboot** and wait (up to 3 minutes).
6. **Verify** on five axes: `urls` (margeURL points at TouchHub), `pairing` (the speaker must carry TouchHub's own account ID; a missing or foreign one, for example the old Bose account, is replaced via HTTP `/setMargeAccount` or telnet `envswitch accountid set`, then the migration waits for the speaker to load the account before it writes presets, see D26), `presets` (foreign and Bose orion radio presets re-pointed at TouchHub), `radio` (preset 1 is played; an empty slot 1 gets a test station, existing presets are never overwritten for the test; the speaker returns to standby afterwards), `zone`.

Running the migration again is safe: an already migrated speaker is only re-verified.

## Commands
```bash
touchhub-cli migrate scan 192.168.178.88
touchhub-cli migrate start 192.168.178.88          # asks for confirmation
touchhub-cli migrate verify 192.168.178.88
touchhub-cli migrate revert 192.168.178.88 --to backup --restore-presets
touchhub-cli migrate revert 192.168.178.88 --to bose
touchhub-cli migrate presets 192.168.178.26         # restore presets of the pre-migration backup, radio via TouchHub
touchhub-cli backup list F45EAB000020
touchhub-cli usb prepare E:                        # Windows, or /dev/sdX on Linux (--ext2 available)
```
`--server http://<hub>:8000` overrides the URL handed to the speaker; otherwise `public_url` from the config (or the detected LAN address) is used.

## Foreign presets
Presets that point at community servers (`soundploy.gmuth.de`, other orion style servers) or at Bose's own `content.api.bose.io` orion adapter carry the station as base64 JSON in a `data` parameter. TouchHub decodes it, stores the station, and rewrites the preset to its own orion endpoint, whose stream URL is TouchHub's stream proxy. After migration no preset depends on a foreign host.

## USB stick
1. `touchhub-cli usb prepare <drive>`: one partition, MBR, boot flag, FAT32, empty file `remote_services`. The disk is shown and must be confirmed; system, boot and non-USB disks are refused. Some devices only accept EXT2: use `--ext2` on Linux.
2. Stick into the speaker's service port, unplug power, wait 10 seconds, plug in.
3. Continue the migration. At the end remove the stick. SSH then closes after the next reboot. `--persist-ssh` writes `/mnt/nv/remote_services` and leaves root SSH without password open permanently; it is off by default.

## DNS redirection
Pointing `*.bose.com` at TouchHub via DNS works without SSH or telnet, but HTTPS hosts fail on certificates. It is a documented emergency option only and not part of the wizard.

## Lessons from the real speakers
- **ST20** (already on a community server): telnet migration, foreign presets re-pointed, preset 1 played after about 3 s of buffering.
- **ST300** (still on the Bose cloud): right after the reboot `/info` still showed the Bose account; a little later the speaker dropped it and lacked `LOCAL_INTERNET_RADIO`. After pairing with TouchHub's account the radio sources appeared, but the speaker loaded an empty preset list from the new account. `migrate presets` restored them from the backup. The migration now pairs first, waits, and only then writes presets.
- Before migration a speaker without `LOCAL_INTERNET_RADIO` can still play TouchHub stations through UPnP (the web UI does this automatically); presets need the migration.
