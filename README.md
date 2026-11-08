# TouchHub

Self-hosted replacement for the Bose SoundTouch cloud (shut down on 2026-05-06). TouchHub keeps presets, internet radio and multiroom working on unmodified speakers, migrates new speakers in a few clicks and comes with a web UI and an Android app.

> Status: phase 3. Cloud emulation, migration, radio search, presets, multiroom groups, API v1 and the web UI work. ST300 extras, the Android app and deployment polish follow.

## Quickstart (development)

```bash
make build                                   # web UI + bin/touchhubd, bin/touchhub-cli, bin/touchhub-fakebox
make bundle                                  # dist/ bundle for deploy/proxmox/create-lxc.sh
bin/touchhub-cli discover                    # SSDP + mDNS
bin/touchhub-cli discover --scan             # also probe the local /24
bin/touchhub-cli device info 192.168.178.88  # everything a speaker exposes, read-only
make fakebox                                 # simulated ST20 on 127.0.0.1
```

Web UI: `http://<server>:8000`. API: `docs/API.md`. See also `docs/ARCHITECTURE.md`, `docs/DECISIONS.md`,
`docs/MIGRATION.md`, `docs/TROUBLESHOOTING.md` and `docs/DEVICE-NOTES.md`.

## License
MIT
