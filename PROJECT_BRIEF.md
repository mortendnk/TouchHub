# TouchHub – Projekt-Brief für Claude Code

Du setzt dieses Projekt eigenständig und vollständig um. Der Auftraggeber (Morten) will minimal eingebunden werden und am Ende ein fertiges, getestetes System. Lies diesen Brief komplett, bevor du die erste Datei anlegst. Alle Entscheidungen, die hier stehen, sind getroffen. Frag nur an den unter "Checkpoints" genannten Stellen nach, sonst entscheide selbst und dokumentiere die Entscheidung in `docs/DECISIONS.md`.

Sprache: Code, Kommentare, Commit-Messages und README auf Englisch. UI-Texte der App in Deutsch und Englisch (i18n, Deutsch als Default). Keine Gedankenstriche (em-dashes) in Texten.

---

## 0. Ziel in einem Satz

Ein selbst gehostetes System, das alle Bose-SoundTouch-Geräte im Heimnetz nach der Abschaltung der Bose-Cloud (6. Mai 2026) vollständig weiterbetreibt: ein Server im Proxmox-LXC ersetzt die Bose-Cloud, ein Migrations-Assistent nimmt unmodifizierte Boxen mit wenigen Klicks ins System auf, und eine moderne Android-App ersetzt die alte Bose-App und kann mehr als diese.

---

## 1. Harte Fakten (verifiziert, nicht ändern)

### 1.1 Was Bose abgeschaltet hat und was lokal weiterläuft
- Cloud-Abschaltung am 6. Mai 2026. Bose hat die SoundTouch Web API offiziell dokumentiert und freigegeben (PDF "SoundTouch-Web-API.pdf", v1.0 vom 7. Januar 2026).
- Weiterhin ohne Cloud: lokale Web-API (Port 8090, XML), WebSocket-Events (Port 8080, Subprotokoll `gabbo`), UPnP/DLNA-Renderer (Port 8091, AVTransport), Multiroom-Zonen (Gerät zu Gerät über `/setZone`), AUX, Bluetooth, AirPlay (nur Modelle mit AirPlay), Spotify Connect, HDMI/TV bei Soundbars.
- Ohne Cloud kaputt: Presets (Hardware-Tasten 1 bis 6 und App), TuneIn/Radio-Browsing, Stereo-Pairing beim ST10, Firmware-Updates, Account-Login.

### 1.2 Wie die Box mit der Cloud spricht
Die Firmware liest beim Boot `/opt/Bose/etc/SoundTouchSdkPrivateCfg.xml` mit vier URL-Feldern:
`<margeServerUrl>` (Accounts/Streaming, Host `streaming.bose.com`), `<bmxRegistryUrl>` (Content-Registry, `bmx.bose.com`), `<swUpdateUrl>` (`updates.bose.com`), `<statsServerUrl>` (`stats.bose.com`).
Alle vier lassen sich unabhängig auf einen eigenen HTTP-Server zeigen lassen. Mit `http://`-URLs ist kein TLS und kein Custom-CA nötig. Das ist der komplette "Flash": keine Firmware-Änderung, kein Image, kein Brick-Risiko.

### 1.3 Drei Wege, die URLs zu setzen (Reihenfolge = Präferenz)
1. **Telnet-Diagnose-Shell auf TCP 17000** (kein SSH, kein USB). Auf ST10/ST20/ST300/Wave III/IV mit FW 27.0.6 offen, ohne Authentifizierung, zeilenorientiertes Plain-TCP, nur eine Session gleichzeitig. Setzt dieselben URL-Felder wie die XML-Methode. Kann keine CA installieren (brauchen wir nicht). Nicht auf allen Firmwares verfügbar, deshalb Probe mit kurzem Timeout, dann Fallback.
2. **SSH + XML-Edit**: SSH-Root wird mit einer leeren Datei `remote_services` im Root eines FAT32-Sticks (manche Geräte brauchen bootable-Flag oder EXT2 mit MBR, siehe soundcork #172 und ueberboese-api "advanced-set-up") plus Stromzyklus aktiviert. Login `ssh -oHostKeyAlgorithms=+ssh-rsa root@<ip>` ohne Passwort. Persistenz: `touch /mnt/nv/remote_services`. `/mnt/nv` ist der einzige beschreibbare, reboot-feste Speicher (ca. 31 MB). `scp` braucht `-O` (kein sftp-server). Rootfs mit `rw` remounten.
3. **DNS-Umleitung** (`*.bose.com` auf Server): ohne SSH möglich, aber HTTPS-Hosts brechen am Zertifikat. Nur als dokumentierte Notlösung, nicht im Wizard.
Binary-Patching wird NICHT implementiert.

### 1.4 Vorhandene Open-Source-Bausteine (nutzen, nicht nachbauen)
- `github.com/gesellix/bose-soundtouch` (Go, MIT, "AfterTouch"): vollständiger Web-API-Client (`pkg/client`), Discovery (`pkg/discovery`, SSDP + mDNS `_soundtouch._tcp`), WebSocket-Events, Marge- und BMX-Emulation (`soundtouch-service`), Migrations-Wizard inkl. Telnet-17000-Pfad (`soundtouch-cli setup migrate`, `setup enable-ssh`, `setup verify`), RadioBrowser, Stream-Proxy, HTTPS/CA, Docs unter https://gesellix.github.io/Bose-SoundTouch/docs/. **Dieses Repo ist die Basis für den Server.** Als Go-Modul einbinden; nur dort forken/patchen, wo nötig, und Patches upstream-fähig halten.
- `github.com/timvw/soundcork` (Python/FastAPI, MIT): Referenz für Marge/BMX-Verhalten, Spotify-Preset-"Kickstart", Shutdown-Emulationstests.
- `github.com/JRpersonal/streborn` (STR, Go): Referenz für On-Device-Agent, Preset-Button-Hooks über den lokalen WebSocket-Bus, HLS-zu-ICY-Proxy, Webhooks. Spotify über go-librespot (GPL-3, daher nicht in unser Binary linken, nur als optionaler Sidecar-Prozess).
- `github.com/thlucas1/bosesoundtouchapi` (Python) und dessen Wiki: beste Dokumentation der inoffiziellen Endpunkte (`/storePreset`, `/audiodspcontrols`, `/productcechdmicontrol`, `/producthdmiassignmentcontrols`, `/selectLocalSource`, `/bassCapabilities`, `/capabilities`, `/navigate`, `/addStation`, `/setZone`, `/addZoneSlave`, `/removeZoneSlave`, `/getZone`, `/name`, `/key`, `/volume`, `/bass`, `/select`, `/now_playing`, `/sources`, `/presets`, `/info`).
- Bose Web API PDF: https://assets.bosecreative.com/m/496577402d128874/original/SoundTouch-Web-API.pdf (Markdown-Fassung: github.com/jaas666/bose-soundtouch-web-api).

### 1.5 Geräte des Auftraggebers
| Gerät | Status | Bekannte Daten |
|---|---|---|
| SoundTouch 20 (Series II/III, Bluetooth) | bereits migriert, Presets zeigen auf fremden Community-Server | IP 192.168.178.88, deviceID F45EAB000020, FW 27.0.6.46330.5043500, moduleType sm2, variant spotty, margeURL aktuell `http://no-marge.com`, 6 Presets `LOCAL_INTERNET_RADIO` mit `stationurl` auf `soundploy.gmuth.de`, Sources READY: AUX, ALEXA, LOCAL_INTERNET_RADIO, TUNEIN; UNAVAILABLE: AIRPLAY, SPOTIFY, BLUETOOTH (UNAVAILABLE heißt nur "gerade kein Client verbunden") |
| SoundTouch 300 Soundbar + Acoustimass 300 Sub | unmodifiziert, FW vermutlich 27.0.6 (Paket `ginger.sm2`) | HDMI ARC, TV-Quelle (`source=PRODUCT`, `sourceAccount=TV`), Dialogmodus über `/audiodspcontrols` (`AUDIO_MODE_DIALOG`), CEC, Bass/Center-Pegel, Sub ist für die Box transparent |
| SoundTouch 30 Series I (kein Bluetooth, kein AirPlay 2) | kommt demnächst, Firmware unbekannt | moduleType vermutlich `mojo`; muss ggf. erst auf 27.0.6 (Paket `scm.stu`, liegt vor) |

Netz: FRITZ!Box, Subnetz 192.168.178.0/24. Server: Proxmox auf ThinkCentre M70q.

---

## 2. Architektur

```
┌──────────────────────────── Proxmox LXC "touchhub" (Debian 12, bridged vmbr0, DHCP) ────────────────────────────┐
│  touchhubd (ein statisches Go-Binary, systemd)                                                                   │
│   ├─ Cloud-Emulation      : marge (/marge), bmx registry, swupdate ("no update"), stats sink   ← Boxen (HTTP)    │
│   ├─ Device Manager       : Discovery (SSDP/mDNS), Registry (SQLite), WS-Subscriber je Box, Health, Reconnect    │
│   ├─ Migration Engine     : Probe → telnet:17000 → SSH/XML → USB-Stick-Assistent; Backup/Restore/Revert           │
│   ├─ Media Services       : RadioBrowser-Suche, Stream-Proxy (ICY, HLS→MP3 via ffmpeg), Preset-Store, Cover-Cache│
│   ├─ Automation           : Sleep-Timer, Wecker, Szenen, Webhooks, optional MQTT (Home Assistant Discovery)      │
│   ├─ Public API v1 (JSON) : REST + WebSocket-Fanout, OpenAPI 3.1, API-Key                                        │
│   └─ Web-UI (eingebettet) : Admin + vollwertige Fernbedienung als PWA (Fallback für iOS/Desktop)                 │
└──────────────────────────────────────────────────────────────────────────────────────────────────────────────────┘
          ▲ JSON/WS                                   ▲ XML 8090 / WS 8080 / UPnP 8091 (Direktpfad bei Serverausfall)
┌─────────┴───────────┐                     ┌─────────┴──────────┐
│ Android-App (Kotlin)│                     │ SoundTouch-Geräte  │
└─────────────────────┘                     └────────────────────┘
```

Grundsätze:
- Die Boxen bleiben auf Stock-Firmware. Der Server ist die einzige Komponente, die "Cloud" spielt.
- Der Server ist zustandsführend für Presets, Gruppen, Szenen. Die App ist ein Client. Fällt der Server aus, kann die App im Direktmodus (8090/8080) weiterhin Lautstärke, Quelle, Play/Pause, Presets abspielen und Zonen bilden.
- Jede Änderung an einer Box ist idempotent, hat ein Backup und ein `revert`.
- Keine Firmware-Updates ohne ausdrückliche Freigabe: swupdate-Endpunkt antwortet standardmäßig "kein Update", kann aber pro Gerät auf "liefere lokale Datei X" gestellt werden (für die ST30 Series I, die ggf. erst auf 27.0.6 muss; die `.stu`-Pakete liegen beim Auftraggeber).

---

## 3. Repository-Layout (Monorepo)

```
touchhub/
├─ README.md                      Quickstart in 10 Zeilen, Screenshots
├─ docs/                          ARCHITECTURE.md, DECISIONS.md, MIGRATION.md, API.md (generiert), TROUBLESHOOTING.md, DEVICE-NOTES.md
├─ server/                        Go 1.22+, go.mod: module github.com/<owner>/touchhub/server
│  ├─ cmd/touchhubd/              Daemon
│  ├─ cmd/touchhub-cli/           CLI (Discovery, Migration, USB-Stick-Prep, Diagnose)
│  ├─ internal/cloudemu/          marge, bmx, swupdate, stats
│  ├─ internal/devices/           Registry, WS-Subscriber, Capabilities je Modell
│  ├─ internal/migrate/           Probe, telnet17000, sshxml, usbprep, backup, revert
│  ├─ internal/media/             radiobrowser, streamproxy, presets, artwork
│  ├─ internal/automation/        timers, scenes, webhooks, mqtt
│  ├─ internal/api/               REST v1, WS, OpenAPI, auth
│  ├─ internal/store/             SQLite (modernc.org/sqlite, pure Go), Migrations
│  ├─ web/                        Web-UI (Vite + React + TS, Tailwind, eingebettet via embed.FS)
│  └─ testdata/, internal/fakedevice/   Simulierte SoundTouch-Box (8090/8080/8091/17000) für Tests
├─ android/                       Kotlin, Gradle KTS, Jetpack Compose, Material 3
├─ deploy/
│  ├─ proxmox/create-lxc.sh       Ein Befehl auf dem Proxmox-Host, siehe §6
│  ├─ docker/                     Dockerfile (distroless) + compose.yaml (Alternative)
│  └─ systemd/touchhubd.service
├─ .github/workflows/             ci.yml (go test, vet, golangci-lint, web build, android assemble+unit tests, release)
└─ Makefile
```

---

## 4. Server: Funktionsumfang im Detail

### 4.1 Cloud-Emulation (`internal/cloudemu`)
- Marge: Account-Pairing ohne echten Account (`/setMargeAccount`-Flow, siehe gesellix "Health QuickFix" für leeres `margeAccountUUID`), Preset-Sync, Recents, Sources, Device-Info-Persistenz. Verhalten gegen soundcork- und gesellix-Implementierung abgleichen; deren Shutdown-Emulationstests als Testfixtures übernehmen.
- BMX: Content-Registry für TuneIn/LOCAL_INTERNET_RADIO/Spotify-Tokens. Radio über `LOCAL_INTERNET_RADIO` + `stationurl` auf den eigenen Stream-Proxy, nicht auf fremde Hosts.
- swupdate: Standard "kein Update". Opt-in pro Gerät: Ausliefern einer lokal abgelegten `.stu` (Pfad in Config), nur nach explizitem Bestätigen in der UI. Niemals automatisch.
- stats: Senke, loggt nur Zähler.

### 4.2 Device Manager (`internal/devices`)
- Discovery alle 60 s (SSDP + mDNS), manuelle IP-Eingabe möglich, statische Zuordnung über deviceID (MAC), IP-Wechsel wird erkannt.
- Pro Gerät eine persistente WS-Verbindung (8080, `gabbo`) mit Backoff; alle Events (nowPlaying, volume, presets, zone, sources, connectionState, errors) normalisiert in ein internes Event-Modell und per Server-WS an Clients verteilt.
- Capability-Profile je Modell aus `/capabilities` + `/info` (type, moduleType, variant): ST10 (TTS-Notifications, Stereo-Pair), ST20/30 (Standard), ST300 (HDMI/TV/DSP/CEC), Portable, Wave, SA-4/5, Adapter. Unbekannte Modelle: Generic-Profil, nie Absturz.
- Health: last seen, firmware, margeURL-Zustand ("Bose", "TouchHub", "fremd", "none"), SSH offen ja/nein (nur Info), Telnet erreichbar ja/nein.

### 4.3 Migration Engine (`internal/migrate`) – das "Flash"-Erlebnis
Wizard in Web-UI und App, pro Gerät oder für alle neuen Geräte auf einmal:
1. **Scan**: Gerät gefunden, Modell/Firmware anzeigen, Zustand der vier URLs ermitteln (über telnet oder, wenn SSH offen, über XML lesen; sonst "unbekannt").
2. **Firmware-Check**: < 27.0.6 → Hinweis und optionaler geführter Update-Pfad über swupdate-Opt-in (§4.1), sonst weiter.
3. **Backup**: alles, was lesbar ist (info, presets, sources, name, zone, bass, capabilities, ggf. XML-Datei) als JSON/XML-Snapshot in SQLite + `backups/<deviceID>/<timestamp>/`.
4. **Methode wählen (automatisch)**: Probe `tcp/17000` mit 2 s Timeout → wenn offen: URL-Flip per Telnet (vier Felder auf `http://<server-ip>:<port>/...`), Reboot per Telnet (`sys reboot`). Wenn zu: Probe SSH 22 → wenn offen: XML-Edit + Reboot. Wenn beides zu: USB-Assistent (§4.3.1).
5. **Verify**: nach Reboot `/info` lesen, `margeURL` muss auf Server zeigen, Pairing durchführen (`setMargeAccount`/bare), Testpreset setzen und per `/key PRESET_1` abspielen, Ergebnis grün/rot je Achse (URLs, Pairing, Presets, Radio, Zone).
6. **Revert**: jederzeit auf Bose-URLs oder auf Backup-Zustand zurück.
- Alle Telnet-Kommandos aus dem gesellix-TELNET-COMMAND-REFERENCE übernehmen und gegen die Fake-Box testen. Genau eine Session, Timeouts überall, nie blind Befehle senden, jedes Kommando-Echo validieren.
- Bereits migrierte Geräte mit fremder margeURL (Fall ST20 mit `no-marge.com` / `soundploy.gmuth.de`): erkennen, Presets importieren (Sendername/Stream-URL auflösen, soweit möglich), auf TouchHub umziehen.

#### 4.3.1 USB-Assistent (nur Fallback)
- CLI `touchhub-cli usb prepare <laufwerk>`: schreibt FAT32 mit MBR und Boot-Flag, legt `remote_services` an (Windows via diskpart-Skript, Linux via sfdisk/mkfs.vfat; jeweils mit Sicherheitsabfrage und Laufwerksanzeige). Zweite Option `--ext2` für Geräte, die FAT ablehnen.
- Web-UI zeigt Schritt-für-Schritt-Bild: Stick rein, Strom aus/an, warten, "Weiter". Danach läuft automatisch SSH/XML. Am Ende Hinweis "Stick entfernen". Persistenz optional (`/mnt/nv/remote_services`), Default: aus, weil es SSH-Root ohne Passwort dauerhaft offen lässt.

### 4.4 Media (`internal/media`)
- RadioBrowser (radio-browser.info, Server-Liste per DNS SRV auflösen, Caching): Suche nach Name/Land/Tag/Codec, Favoriten, Logo-Cache.
- Stream-Proxy: jede Station wird als `http://<server>/stream/<id>` an die Box gegeben; Proxy liefert ICY/MP3/AAC durch, HLS wird mit ffmpeg (Pflicht-Dependency im LXC) nach MP3 gewandelt. Metadaten (ICY StreamTitle) in nowPlaying einspeisen.
- Presets: 6 Slots pro Gerät, zusätzlich unbegrenzte "App-Presets". Speichern über `/storePreset`; Preset-Namen und Cover aus RadioBrowser. Spotify-Presets über den soundcork-"Kickstart"-Mechanismus (einmal über Spotify Connect gespielt, dann speicherbar).
- Eigene Streams/URLs, lokale Dateien per DLNA (Server kann als UPnP-Media-Server fungieren: Ordner freigeben, Box spielt per AVTransport).
- TTS/Ansagen: ST10 nativ (`/speaker`), alle anderen über kurzen AVTransport-Play einer WAV mit Rückkehr zur vorherigen Quelle.

### 4.5 Multiroom und Szenen
- Zonen über lokale API, Master/Slave, Drag-and-drop in App. Dauerhafte Gruppen, die nach Reboot/WLAN-Ausfall automatisch neu gebildet werden (Vorbild STR).
- Szenen: "Alle an mit Preset 2 auf 30 %", "TV-Modus: ST300 auf TV + Dialog an, Rest aus". Auslösbar per App, Webhook, Zeitplan, MQTT.

### 4.6 Public API v1
- REST unter `/api/v1`, JSON, OpenAPI 3.1 generiert (z. B. `oapi-codegen`), API-Key im Header (vom Server beim ersten Start erzeugt, in UI sichtbar, pro Client rotierbar). WS `/api/v1/events`.
- Ressourcen: devices, device/{id}/{state,volume,bass,source,key,presets,zone,dsp,hdmi,cec,name}, radio/search, streams, presets, groups, scenes, timers, migration/{scan,start,status,revert}, system/{health,backup,restore,update}.
- Jede Endpunkt-Aktion muss auch per `touchhub-cli` gehen.

### 4.7 Web-UI
- Vite + React + TypeScript + Tailwind, eingebettet. Zwei Bereiche: "Steuern" (Fernbedienung, Presets, Radio, Gruppen) und "Verwalten" (Geräte, Migration, Backups, Automationen, API-Keys, Logs). PWA-Manifest + Service Worker, damit iOS/Desktop die gleiche Oberfläche haben.
- Design: gleiches Designsystem wie die App (siehe §5.4), responsive, dunkel/hell.

### 4.8 Qualität und Sicherheit
- Go: `golangci-lint` sauber, `go vet`, Race-Detector in CI, Tabellen-Tests, Integrationstests gegen `internal/fakedevice`.
- Fake-Box deckt ab: XML-API 8090 (alle genutzten Endpunkte, inkl. Fehlerfälle), WS 8080 mit Events, UPnP 8091 (AVTransport minimal), Telnet 17000 (Kommandoecho, Varianten "offen", "zu", "Befehl unbekannt"), Modellprofile ST20/ST30/ST300/ST10.
- Server hört standardmäßig nur im LAN; API-Key Pflicht für Schreibzugriffe; Admin-Login für Web-UI (Passwort beim ersten Start gesetzt); kein offener Port nach außen; Boxen-Ports sind unauthentifiziert, das wird in TROUBLESHOOTING.md klar benannt.
- Strukturierte Logs (slog, JSON optional), Log-Level per Config, `/metrics` Prometheus optional.
- Backups: SQLite + backups/-Ordner nächtlich als tar.gz, Restore per CLI.

---

## 5. Android-App

### 5.1 Stack
Kotlin 2.x, Gradle KTS, minSdk 26, targetSdk aktuell, Jetpack Compose + Material 3 (dynamic color), Navigation Compose, Hilt, Kotlin Coroutines/Flow, Retrofit + OkHttp (WS), kotlinx.serialization, Coil, DataStore, Room (Offline-Cache), WorkManager. Architektur: MVVM + Repository, klare Module `:app`, `:core:network`, `:core:device` (Direktmodus XML 8090/WS 8080), `:core:ui`, `:feature:*`.

### 5.2 Verbindung
- Beim ersten Start: Server automatisch per mDNS (`_touchhub._tcp`) finden, sonst IP eingeben, API-Key per QR-Code aus der Web-UI scannen.
- Direktmodus: ohne Server erkennt die App Boxen selbst (mDNS `_soundtouch._tcp` + SSDP) und steuert sie direkt. Alles, was die lokale API hergibt, muss im Direktmodus funktionieren; serverabhängige Funktionen (Radio-Suche, Szenen, Timer) sind dann ausgegraut mit Hinweis.

### 5.3 Funktionen (alles, was die Bose-App konnte, plus mehr)
Bose-Parität: Geräteliste mit Status, Now Playing mit Cover/Fortschritt, Play/Pause/Skip/Shuffle/Repeat, Lautstärke + Mute, Bass, Quelle wählen (AUX, Bluetooth, AirPlay-Hinweis, TV/HDMI bei ST300), 6 Presets anzeigen/abspielen/belegen/umbenennen, Multiroom-Gruppen bilden/auflösen/Master wechseln, Gruppenlautstärke, Gerät umbenennen, Standby/Ein, Sleep-Timer, Wecker, Netzwerk-Infos, Geräte-Setup ins WLAN (AP-Modus: Box-AP `Bose SoundTouch XXXX`, Formular auf `http://192.0.2.1`, API `/addWirelessProfile` auf 8090; in der App geführt).
Mehr als Bose: Radio-Suche mit Filtern und Favoriten, beliebig viele App-Presets und Drag-and-drop auf Hardware-Slots, Szenen, Zeitpläne, ST300-Profi-Seite (Dialogmodus, Audio-Sync-Delay, Bass/Center, CEC an/aus, HDMI-Zuordnung), Migrations-Assistent für neue Boxen direkt in der App (ruft Server-API, zeigt USB-Schritte als Fallback), Backups anstoßen, Logs/Health je Gerät, Gruppen-Vorlagen, Widgets.

### 5.4 Android-Integration ("Kompatibilität mit Android erhöhen")
- MediaSession + Media3-Notification: Steuerung aus Sperrbildschirm, Kopfhörer-Tasten, Android Auto-Browsing der Presets/Favoriten (MediaBrowserService), Wear-Steuerung über die Notification.
- Home-Screen-Widgets (Glance): Now Playing + Lautstärke, Preset-Grid je Gerät, Szenen-Buttons.
- Quick-Settings-Tile: Lieblingsgerät Play/Pause.
- App Shortcuts und App-Actions (Assistant: "Spiele Preset 3 im Esszimmer").
- Share-Target: Stream-URL/Spotify-Link aus anderen Apps "an SoundTouch senden" (Spotify-Links öffnen Spotify Connect; Audio-URLs gehen über Stream-Proxy).
- Lokale Dateien vom Handy auf die Box: App startet temporären HTTP-Server + AVTransport-Play.
- Material You, Edge-to-edge, Predictive Back, Tablet-Layout (Listen-Detail), Dark/Light, große Touchziele, TalkBack-Labels.

### 5.5 Design
Modern, ruhig, kein Bose-Look nachbauen. Großes Cover, klare Typo, Lautstärke als großer Slider, Presets als Kacheln mit Senderlogo. Nutze das `frontend-design`-Vorgehen für ein eigenständiges, nicht generisch wirkendes Design und halte Web-UI und App konsistent (gleiche Farbtokens, Icons, Abstände). Keine Werbetexte in der UI.

### 5.6 Qualität
Unit-Tests für Repositories/Parser (XML-Fixtures aus der Fake-Box), Compose-UI-Tests für die Kernscreens, Screenshot-Tests, Lint sauber, R8 aktiv, signierbares Release-Build mit Keystore-Platzhalter, F-Droid-taugliche Lizenz (MIT), keine Tracker.

---

## 6. Deployment auf Proxmox (Ein-Befehl-Erlebnis)

`deploy/proxmox/create-lxc.sh`, auf dem Proxmox-Host als root ausgeführt:
```
bash -c "$(curl -fsSL https://raw.githubusercontent.com/<owner>/touchhub/main/deploy/proxmox/create-lxc.sh)"
```
- Fragt nichts ab, wenn Defaults passen; alle Werte per Umgebungsvariablen überschreibbar (CTID, Hostname, Bridge, Storage, RAM 512 MB, 2 Cores, 4 GB Disk, DHCP).
- Erstellt unprivilegierten Debian-12-LXC am `vmbr0` (bridged, nicht NAT: SSDP/mDNS und die Boxen-Callbacks brauchen das gleiche L2-Netz), setzt `features: nesting=0`, installiert `ffmpeg`, `avahi-daemon` (mDNS-Announce des Servers), lädt das Release-Binary (Checksumme + Signatur prüfen), legt systemd-Unit und `/etc/touchhub/config.yaml` an, startet, wartet auf `/health`, druckt URL, Admin-Erstpasswort und API-Key.
- `touchhub-cli update` aktualisiert das Binary im Container; das Skript ist idempotent (erneuter Lauf = Update).
- Alternative `deploy/docker/compose.yaml` mit `network_mode: host`.
- Statische IP empfohlen, aber nicht nötig: Boxen bekommen die Server-URL beim Migrieren; der Wizard warnt, wenn die Server-IP nicht per DHCP-Reservierung fixiert ist, und bietet an, stattdessen den mDNS-Namen `touchhub.local` zu verwenden (nur, wenn die Fake-Box-Tests zeigen, dass die Firmware mDNS-Namen auflöst; sonst IP).

---

## 7. Arbeitsplan (Phasen, jeweils mit Definition of Done)

1. **Fundament**: Repo, CI, Fake-Box, gesellix-Lib eingebunden, `touchhub-cli discover` und `device info` gegen Fake-Box und gegen echte ST20 (192.168.178.88). DoD: CI grün, CLI zeigt ST20 korrekt.
2. **Cloud-Emulation + Migration**: marge/bmx/swupdate/stats, Migration über telnet und SSH/XML, Backup/Verify/Revert, USB-Prep. DoD: Fake-Box in allen drei Modi migriert; echte ST20 von `no-marge.com` auf TouchHub umgezogen, Hardware-Preset 1 spielt einen Radiosender aus dem Stream-Proxy.
3. **Media + Presets + Zonen + API v1 + Web-UI**: DoD: Radio-Suche, Presets, Gruppen aus Web-UI; OpenAPI veröffentlicht; PWA installierbar.
4. **ST300-Migration + Profi-Features**: DoD: ST300 migriert, TV/HDMI/Dialog/CEC aus Web-UI steuerbar, Szene "TV-Modus" funktioniert.
5. **Android-App**: Direktmodus zuerst (funktioniert auch ohne Server), dann Server-Modus, dann Android-Integration. DoD: alle Punkte aus §5.3/5.4, Release-APK gebaut.
6. **Deployment + Doku + Härtung**: LXC-Skript, Docker, Backups, Troubleshooting, Sicherheitsabschnitt. DoD: frischer LXC in < 3 Minuten betriebsbereit, README-Quickstart stimmt.
7. **Abnahme-Checkliste** (`docs/ACCEPTANCE.md`) komplett abgearbeitet, inklusive ST30 Series I, sobald vorhanden: Firmware prüfen, ggf. Update über swupdate-Opt-in, migrieren.

Für jede Phase: Branch, PR gegen `main`, Squash-Merge, Changelog. Commit-Nachrichten mit Conventional Commits.

---

## 8. Checkpoints (die einzigen Stellen, an denen du nachfragst)

1. Vor dem ersten Schreibzugriff auf ein echtes Gerät (Phase 2, ST20): kurze Zusammenfassung des geplanten Eingriffs und des Rollbacks, dann Freigabe abwarten.
2. Vor der ST300-Migration (Phase 4): dito.
3. Falls ein Firmware-Update einer Box nötig ist: immer fragen.
Alles andere entscheidest du selbst.

---

## 9. Was ausdrücklich NICHT gemacht wird
- Keine Firmware-Images entpacken, patchen, signieren oder flashen. Keine Binary-Patches auf den Boxen.
- Keine Abhängigkeit von fremden Community-Servern im Betrieb.
- Keine Cloud, keine Telemetrie, keine Accounts außer dem lokalen Admin.
- Kein GPL-Code statisch ins Server-Binary (go-librespot nur als optionaler Sidecar).

---

## 10. Quellen (für Detailfragen zuerst hier nachlesen)
- Bose EOL-Seite: https://www.bose.co.uk/soundtouch-end-of-life
- Bose Web API PDF: https://assets.bosecreative.com/m/496577402d128874/original/SoundTouch-Web-API.pdf
- gesellix Docs-Index: https://gesellix.github.io/Bose-SoundTouch/docs/
  - Redirect-Methoden: https://gesellix.github.io/Bose-SoundTouch/docs/analysis/DEVICE-REDIRECT-METHODS/
  - Telnet-17000-Methode: https://gesellix.github.io/Bose-SoundTouch/docs/analysis/TELNET-MIGRATION-METHOD/
  - Telnet-Kommandoreferenz: https://gesellix.github.io/Bose-SoundTouch/analysis/TELNET-COMMAND-REFERENCE.html
  - Migrationsleitfaden: https://gesellix.github.io/Bose-SoundTouch/guides/MIGRATION-GUIDE.html
  - On-Device-Install (SSH-Details): https://gesellix.github.io/Bose-SoundTouch/docs/guides/ON-DEVICE-INSTALL-WALKTHROUGH/
  - Initial-Setup ohne Cloud: https://gesellix.github.io/Bose-SoundTouch/docs/guides/DEVICE-INITIAL-SETUP/
  - API-Endpunkte: https://gesellix.github.io/Bose-SoundTouch/reference/API-ENDPOINTS.html
  - Community-Tool-Übersicht: https://gesellix.github.io/Bose-SoundTouch/analysis/bose-soundtouch-community-tools.html
- soundcork: https://github.com/timvw/soundcork
- STR / SoundTouch Reborn: https://github.com/JRpersonal/streborn/wiki
- bosesoundtouchapi (Endpunkt-Modelle): https://bosesoundtouchapi.readthedocs.io/
- SoundTouchPlus Modellnotizen (ST300): https://github.com/thlucas1/homeassistantcomponent_soundtouchplus/wiki/SoundTouch-Model-Notes
- USB-Stick EXT2-Variante: https://julius-d.github.io/ueberboese-api/advanced-set-up.html
