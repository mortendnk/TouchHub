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

## D9: Cloud emulation reuses gesellix handlers
`internal/cloudemu` mounts the speaker-facing marge, BMX, orion, customer, oauth and event routes of `gesellix/bose-soundtouch/pkg/service/handlers` on a chi router. Their state lives in a file datastore under `<data_dir>/cloud` ("cloud mirror"); TouchHub's own state (devices, backups, runs, stations, settings) is in SQLite. The admin UI, setup and management routes of soundtouch-service are not mounted. swupdate and the stats sink are TouchHub's own code.

## D10: Own migration engine on top of gesellix primitives
`setup.Manager.MigrateSpeaker` requires the gesellix datastore readiness checks and its SSH client hard-codes port 22, which makes it untestable against the fake device. TouchHub therefore implements the orchestration itself (scan, backup, apply, reboot, five-axis verify, revert) using the gesellix telnet client, the same telnet command sequence and reply validation, and a small SSH client with the same legacy algorithm set but a configurable port. A `Port` field for gesellix `pkg/ssh` would be a good upstream patch.

## D11: Telnet layer model (also in the fake device)
`sys configuration` changes only the runtime layer; `envswitch boseurls set` commits the whole runtime layer to a persistence layer that wins over the XML file at boot. This follows the gesellix telnet command reference. D6 is superseded.

## D12: Telnet session retry
The shell accepts one session and drops a new connection while the previous one is still being torn down. Opening a session retries up to four times with 700 ms pauses.

## D13: swupdate index
Default answer is an empty `<INDEX>`, so no device ever starts an update by itself (even one below 27.0.6). With an explicit approval the index lists the device's product IDs (taken from Bose's captured index) with the local `.stu`, served under a random token. The CRC is CRC32 (IEEE) of the file; whether the firmware validates it this way is unverified and will be checked at checkpoint 3 before any real update.

## D14: Radio verification
The radio axis plays preset 1. If slot 1 is empty, a test station (Deutschlandfunk, changeable via setting `migration.test_stream`) is stored there; occupied slots are never overwritten. A speaker that was in standby is returned to standby.

## D15: Minimal API v1 and LXC script pulled forward
To migrate the real ST20 onto the LXC (checkpoint 1 answer: "LXC first"), the migration endpoints of API v1 (`/api/v1/migration/{scan,start,verify,revert}`, API key auth) and `deploy/proxmox/create-lxc.sh` were built before phase 3 and 6. The CLI gained `--api/--api-key` so migrations run on the server that owns the data. The rest of API v1 and the deployment polish follow in their phases.

## D16: LXC bundle install without GitHub release
`create-lxc.sh` accepts `TOUCHHUB_BUNDLE=/path/touchhub-linux-amd64.tar.gz` (checksum file next to it is verified) in addition to downloading a release. The systemd unit omits namespace based hardening because it fails (226/NAMESPACE) in unprivileged containers without nesting.
