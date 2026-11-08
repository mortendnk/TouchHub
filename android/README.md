# TouchHub for Android

Kotlin, Jetpack Compose and Material 3. The app talks to a TouchHub server and falls back to controlling the
speakers directly when the server is not reachable (or when it is set up without a server).

## Modules
| Module | Content |
|---|---|
| `:core:model` | data classes shared by server and direct mode (JVM) |
| `:core:network` | TouchHub API v1 client (Retrofit, kotlinx.serialization) and the events WebSocket (JVM) |
| `:core:device` | direct mode: SoundTouch XML API (8090), gabbo WebSocket (8080), UPnP playback (8091), SSDP, a one-file HTTP server (JVM) |
| `:core:data` | settings (DataStore), cache (Room), mDNS browsing, `SpeakerRepository` (server first, direct fallback), Hilt |
| `:core:ui` | theme from `server/web/src/design/tokens.json`, `SafeSlider`, `StationArt`, cards |
| `:app` | screens, navigation, media session, widgets, quick settings tile, share target, sleep timer worker |

## What it does
- **Setup**: finds the server via mDNS (`_touchhub._tcp`), or enter the address; scan the API key as QR code from
  the web UI (*Verwalten > Android-App verbinden*). "Ohne Server" starts direct mode.
- **Speakers**: now playing with station logo and song title, power, play/pause, skip, sources (AUX, Bluetooth,
  TV), volume (drag-only slider plus -/+ steps), bass, six presets (tap plays, long press assigns), soundbar
  settings for the ST300, multiroom zones, sleep timer, rename, network info.
- **Radio** (server): radio-browser search with country and genre, favorites, play, put on a preset.
- **Scenes** (server): scenes including TV mode, persistent groups with group volume, alarms.
- **Manage**: add speakers by IP, migration wizard, Wi-Fi setup of new speakers (AP mode), backups, logs,
  play a file from the phone, settings (maximum volume, Material You colors).
- **Android integration**: media notification and lock screen controls, headset buttons, system volume keys
  control the speaker, Wear OS through the notification, Android Auto browsing of presets and favorites
  (and voice search), three home screen widgets (now playing, presets, scenes), a quick settings tile,
  app shortcuts, a Google Assistant App Action ("Spiele Preset 3 im Esszimmer"), "Send to SoundTouch" from
  other apps (stream URLs, Spotify links open Spotify Connect, audio files are served from the phone).

## Volume safety
The slider only follows a drag of its knob; taps on the track do nothing. In direct mode the app never sets more
than the configured maximum and raises by at most 20 per step; with a server, the server enforces its own
limits (`safety` in `config.yaml`).

## Build
Requires JDK 17+ and the Android SDK (platform 36). From `android/`:

```bash
./gradlew testDebugUnitTest      # unit, Robolectric UI and screenshot tests
./gradlew lintDebug
./gradlew assembleRelease        # R8; signed if keystore.properties exists
```

Screenshot tests write to `app/build/outputs/roborazzi/` (`-Proborazzi.test.record=true`).

### Signing
Create `android/keystore.properties` (never committed):

```
storeFile=touchhub-release.jks
storePassword=...
keyAlias=touchhub
keyPassword=...
```

Without it, `assembleRelease` produces `app-release-unsigned.apk`. Keep the keystore: updates must be signed
with the same key.
