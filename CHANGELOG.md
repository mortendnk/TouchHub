# Changelog

## Unreleased

### Phase 1: Foundation
- Monorepo layout, Makefile, CI workflow (Go vet/test/race/lint, web and Android jobs activate once those projects exist).
- `internal/fakedevice`: simulated SoundTouch speaker (XML API 8090, gabbo WebSocket 8080, UPnP AVTransport 8091, telnet 17000 with open/closed/unsupported modes, SSH banner) with ST10, ST20, ST30 and ST300 profiles based on captures from real devices.
- `internal/devices`: endpoint parsing, model capability profiles, marge URL classification, firmware checks, read-only inspection, discovery (SSDP, mDNS, subnet scan, manual hosts).
- `media.ResolveForeignStation`: decodes station data from community and Bose orion preset URLs.
- `touchhub-cli discover` and `touchhub-cli device info`; `touchhub-fakebox`; `touchhubd` skeleton with `/health`.
