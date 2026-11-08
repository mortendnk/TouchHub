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
- Before migration `statsServerUrl` pointed at `http://morten.local:8000`, a leftover from earlier experiments.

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

## Discovery on this LAN
SSDP finds both devices, mDNS finds none, the /24 subnet scan finds both.
