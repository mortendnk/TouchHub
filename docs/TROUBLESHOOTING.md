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
