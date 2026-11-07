# TouchHub

Self-hosted replacement for the Bose SoundTouch cloud (shut down on 2026-05-06). TouchHub keeps presets, internet radio and multiroom working on unmodified speakers, migrates new speakers in a few clicks and comes with a web UI and an Android app.

> Status: phase 1 (foundation). Discovery and read-only device inspection work; cloud emulation and migration follow.

## Quickstart (development)

```bash
make build                                   # bin/touchhubd, bin/touchhub-cli, bin/touchhub-fakebox
bin/touchhub-cli discover                    # SSDP + mDNS
bin/touchhub-cli discover --scan             # also probe the local /24
bin/touchhub-cli device info 192.168.178.88  # everything a speaker exposes, read-only
make fakebox                                 # simulated ST20 on 127.0.0.1
```

See `docs/ARCHITECTURE.md`, `docs/DECISIONS.md` and `docs/DEVICE-NOTES.md`.

## License
MIT
