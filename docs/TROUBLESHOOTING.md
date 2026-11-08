# Troubleshooting

## Security notes
- **Speaker ports are unauthenticated.** Anyone on the LAN can control a SoundTouch speaker through its own ports
  (8090 XML API, 8080 WebSocket, 8091 UPnP, telnet 17000, and SSH 22 as root without a password while
  `remote_services` is active). TouchHub cannot change that without modifying the firmware, which it never does.
  Keep speakers in a trusted network, or in a separate VLAN or SSID that the TouchHub server can reach.
- TouchHub's own API needs an API key or a web UI login for every request. It listens on the LAN only; do not
  forward port 8000 from the internet.
- After a USB migration with `--persist-ssh` the speaker keeps SSH open permanently. Without that flag (the
  default) SSH closes again once the stick is removed and the speaker reboots.

## The web UI cannot be installed as an app
Browsers allow service workers and installation only on HTTPS or `localhost`. Speakers need plain HTTP, so
touchhubd serves HTTP (D21 in DECISIONS.md). Options:

1. A reverse proxy with a valid certificate in front of touchhubd, for example Caddy:

   ```
   touchhub.home.example {
       reverse_proxy 192.168.178.109:8000
   }
   ```

   Open the UI at `https://touchhub.home.example` and install it from there. Keep `public_url` on the plain
   `http://<lxc-ip>:8000` address; that is what speakers use. The proxy must pass WebSocket upgrades and the
   `Host` header (Caddy and Nginx Proxy Manager do by default).
2. Without HTTPS the UI works in every browser, it just is not installable.

## A speaker shows "offline"
- `touchhub-cli devices` on the server shows the address TouchHub uses. If the speaker got a new IP address,
  discovery picks it up within a minute. Reserve its address in the router to avoid this.
- Discovery uses SSDP and mDNS. If the network blocks multicast, add speakers by address (web UI,
  `touchhub-cli devices add <ip>`) or list them under `discovery.hosts` in `config.yaml`.

## A migrated speaker loses its presets or plays nothing
- `touchhub-cli migrate verify <ip>` checks URLs, pairing, presets, radio and zone.
- The server address must not change: speakers keep the URL they were given. Reserve the LXC's IP address in the
  router (FRITZ!Box: Heimnetz > Netzwerk > Gerät bearbeiten > "Immer die gleiche IPv4-Adresse").
- `touchhub-cli system logs` shows stream proxy errors (unreachable stations, ffmpeg problems).

## Proxmox shows "Systemd 252 detected. You may need to enable nesting."
Harmless for TouchHub. The container is created with `nesting=0` on purpose (fewer privileges); touchhubd does not
need nesting. If you want the warning gone: `pct set <ctid> --features nesting=1 && pct reboot <ctid>`.

## Updating
- Proxmox host: run the installer again (`CTID=<ctid>` to pick the container explicitly). Data, configuration,
  API key and password are kept.
- Inside the container: `touchhub-cli update` (latest release, checksum verified) or
  `touchhub-cli update --bundle /root/touchhub-linux-amd64.tar.gz`.

## Backups and restore
touchhubd writes a tar.gz of its database, device backups and cloud mirror every night at 03:30 to
`/var/lib/touchhub/system-backups` and keeps seven. Make one now with `touchhub-cli system backup` or in the web UI.
To restore:

```bash
systemctl stop touchhubd
runuser -u touchhub -- touchhub-cli system restore --yes /var/lib/touchhub/system-backups/touchhub-<time>.tar.gz
systemctl start touchhubd
```

The previous database is kept as `touchhub.db.before-restore`. Copy the archives off the container regularly
(for example with Proxmox's own container backup).

## Forgotten web password
On the server: `runuser -u touchhub -- touchhub-cli password --generate` prints a new one.

## Monitoring
Set `metrics: {enabled: true}` in `config.yaml` for a Prometheus endpoint at `/metrics` (API key as bearer token;
`public: true` drops the key, only on trusted networks).

## Volume limits
`safety.max_volume` caps every volume set through TouchHub, `safety.max_volume_step` (default 20) limits how far a
single command may raise it. Lowering is never limited. Every control action is logged with its sender
(`touchhub-cli system logs`).
