# Device notes

Observations from the real devices on the reference network (192.168.178.0/24). All data was read with GET requests and TCP connect probes only. Raw captures live in `server/internal/fakedevice/testdata/`.

## SoundTouch 20 "Esszimmer" (192.168.178.88)
- deviceID `F45EAB000020`, type `SoundTouch 20`, moduleType `sm2`, variant `spotty`, variantMode `normal`
- Firmware `27.0.6.46330.5043500`
- `margeURL` = `http://no-marge.com`, `margeAccountUUID` = `1000001`
- Telnet 17000: open. SSH 22: open (remote_services already active).
- Six presets, all `LOCAL_INTERNET_RADIO` / `stationurl` pointing at `soundploy.gmuth.de/v2/orion/station?data=<base64 JSON>`. The JSON carries `name`, `streamUrl`, `imageUrl`; TouchHub decodes it (`media.ResolveForeignStation`) to import the stations:
  1 Radio BOB!, 2 SUNSHINE LIVE, 3 Bremen Next, 4 NDR 90,3, 5 RADIO HAMBURG Live, 6 KISS FM
- `/audiodspcontrols` returns the RomPager HTML 404 page (not XML).
- Sources READY: AUX, ALEXA, LOCAL_INTERNET_RADIO, TUNEIN.
- Migrated 2026-11-08 to TouchHub on LXC 109 (`http://192.168.178.109:8000`) via telnet, run #1, backup #1. All five verify axes OK, new account `1000002`, six presets re-pointed at the stream proxy.
- After pressing PRESET_1 the device reports `BUFFERING_STATE` for about 3 s before `PLAY_STATE`; the reboot takes about 25 s until port 8090 answers again.
- Before migration `statsServerUrl` pointed at an earlier test host, a leftover from experiments before TouchHub.

## SoundTouch 300 "Wohnzimmer" (192.168.178.26)
- deviceID `04A316000300`, type `SoundTouch 300`, moduleType `sm2`, variant `ginger`, variantMode `noap`
- Firmware `27.0.6.46330.5043500`; extra components PackagedProduct 1.16.7, DSP 1.9.12, HDMI 1.00.21.20, BASS 01.09.15 (Acoustimass)
- `margeURL` = `https://streaming.bose.com` (unmigrated), account UUID `1000001`
- Telnet 17000: open. SSH 22: closed. Migration will use telnet.
- Sources: no AUX. Neither `LOCAL_INTERNET_RADIO` nor `TUNEIN` is listed (cloud gone), yet the six presets are `LOCAL_INTERNET_RADIO` via `content.api.bose.io/.../orion/station?data=` (base64 padding URL-escaped as `%3D`).
- `/audiodspcontrols`: `audiomode="AUDIO_MODE_DIRECT"` although supported modes are only `AUDIO_MODE_NORMAL|AUDIO_MODE_DIALOG`.
- `/productcechdmicontrol`: attribute `cecmode`, value `CEC_MODE_ALTERNATE`.
- `/producthdmiassignmentcontrols`: `hdmiinputselection_01="HDMI_IN_BUTTON_NONE"`.
- Tone controls bass/treble range -100..100 step 25; level controls center/rear range -100..100 step 10.
- `/bassCapabilities` says `bassAvailable=false`, but `GET /bass` still answers.

### After migration (2026-11-08)
- Migrated via telnet (run #2, backup #2). Right after the reboot `/info` still listed the Bose account `1000001`; a little later the field was empty and the source list lacked `LOCAL_INTERNET_RADIO` (see D26). After pairing with TouchHub's account `1000002` the sources `LOCAL_INTERNET_RADIO`, `RADIO_BROWSER`, `TUNEIN` and `ALEXA` appeared as READY, but the preset list was empty (loaded from the account). Presets were restored from backup #2; preset 1 played after 3 s of buffering.
- Soundbar endpoints: `/audiodspcontrols` (modes NORMAL and DIALOG, delay 0), `/audioproducttonecontrols` (bass 25, treble 0, -100..100 step 25), `/audioproductlevelcontrols` (center 30, rear 0, step 10), `/productcechdmicontrol` (`CEC_MODE_ALTERNATE`), `/producthdmiassignmentcontrols` (`HDMI_IN_BUTTON_NONE`), `/audiospeakerattributeandsetting` (no rear speakers, subwoofer listed but not available), `/rebroadcastlatencymode` (`SYNC_TO_ROOM`). `/bassCapabilities` reports no bass; `/zone` answers 404 while standalone.

- Soundbar settings verified on the real device through TouchHub (2026-11-08, in standby): dialog mode on/off, AV sync 10/0, bass 50/25, treble 25/0, center 40/30, each read back and restored. CEC and HDMI were only written with their current values (changing CEC can switch the TV on). The TV-Modus scene on the real device is left for the acceptance test in daytime.

## GET endpoints that are actions (2026-11-08)
Several SoundTouch endpoints change state on a plain GET and answer `<status>/path</status>`. Reading `/lowPowerStandby` sent both real speakers into low-power standby: HTTP, WebSocket and telnet went silent while ping still answered, Wake-on-LAN did not help, the power button did. Never probe unknown endpoints with GET on a real device. Known action GETs: `/lowPowerStandby`, `/powersaving`, `/enterBluetoothPairing`, `/clearBluetoothPaired`, `/enterPairingMode`, `/clearPairedList`, `/factoryDefault`, `/swUpdateStart`, `/swUpdateAbort`, `/playNotification`, `/selectLastSource`, `/selectLastWiFiSource`, `/selectLastSoundTouchSource`, `/setup`.

Plain reads used by TouchHub: `/info`, `/now_playing`, `/volume`, `/bass`, `/bassCapabilities`, `/presets`, `/sources`, `/capabilities`, `/supportedURLs`, `/getZone`, `/name`, `/networkInfo`, `/netStats`, `/recents`, `/clockDisplay`, `/clockTime`, `/systemtimeout`, `/bluetoothInfo`, `/audiodspcontrols`, `/audioproducttonecontrols`, `/audioproductlevelcontrols`, `/productcechdmicontrol`, `/producthdmiassignmentcontrols`, `/audiospeakerattributeandsetting`, `/rebroadcastlatencymode`.

Read on both speakers: `/clockDisplay` `<clockConfig timezoneInfo="Europe/Berlin" userEnable="false" timeFormat="TIME_FORMAT_24HOUR_ID" brightnessLevel="70" .../>` (also on the ST300, which has no display), `/systemtimeout` `powersaving_enabled=true`, `/bluetoothInfo` only the adapter MAC (no paired list), `/balance` `balanceAvailable=false`, `/listMediaServers` empty, `/language` 2. `/clockTime` month is 0-based (`month="10"` in November). The ST20 had `utcSyncTime="0"` (clock never synced since the cloud shutdown, D39). Only the ST300 knows `/systemtimeoutcontrol` (`autopowerdown`, `screensaver`).

## /speaker needs a Bose app_key (2026-11-08)
`POST /speaker` with a `play_info` (clip URL, made-up `app_key`) hung for 40 s on the real ST20 without playing; a second try with an MP3 stream hung for 15 s. Shortly after, the ST20 dropped off the network completely (no ping) until it was power cycled. TouchHub never calls `/speaker` (D41). UPnP playback (`SetAVTransportURI` + `Play` on port 8091) of the same WAV switched the ST20 to `UPNP`.

UPnP clips (2026-11-08, gong as MP3 from LXC 109): the ST300 does not report the end of a short clip; it stays in `PLAY_STATE` with `<time total="0">1</time>`. A volume set while the ST300 wakes from standby is ignored. TouchHub therefore treats a frozen position at the end as finished (`devices.EndWatch`) and sets the announcement volume again while the clip plays. Result on both speakers: gong at volume 8, back to standby (or to Radio BOB! on the ST20) at volume 10 after about 8 s.

Bluetooth: in pairing mode `now_playing` has `source="BLUETOOTH"`, `playStatus` `INVALID_PLAY_STATUS` and `<connectionStatusInfo status="DISCOVERABLE" deviceName="" />`.

DLNA on this LAN: SSDP finds the media server of a Sonos Beam (`192.168.178.61`); its root lists Attributes, Music Shares, Saved Queues, Internet Radio, Favorites, Queues. No FRITZ!Box media server is active.

## Discovery on this LAN
SSDP finds both devices, mDNS finds none, the /24 subnet scan finds both.
