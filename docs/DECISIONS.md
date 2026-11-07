# Decisions

Decisions taken during implementation that the project brief left open. Newest last.

## D1: Go module path `github.com/mdegn/touchhub/server`
The brief uses `<owner>` as a placeholder. `mdegn` is a stand-in until the repository is published. Renaming is a single search and replace over `server/` plus the Makefile.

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
