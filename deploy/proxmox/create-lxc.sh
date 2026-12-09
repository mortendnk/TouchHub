#!/usr/bin/env bash
# TouchHub: create (or update) a Debian 12 LXC container on a Proxmox VE host.
#
# Run as root on the Proxmox host:
#   bash -c "$(curl -fsSL https://raw.githubusercontent.com/mortendnk/TouchHub/main/deploy/proxmox/create-lxc.sh)"
# or with a local release bundle (no GitHub release needed):
#   TOUCHHUB_BUNDLE=/root/touchhub-linux-amd64.tar.gz bash create-lxc.sh
#
# Every value can be overridden with an environment variable. Running the
# script again updates the binaries in the existing container.
set -euo pipefail

CTID="${CTID:-}"
CT_HOSTNAME="${CT_HOSTNAME:-touchhub}"
BRIDGE="${BRIDGE:-vmbr0}"
STORAGE="${STORAGE:-local-lvm}"
TEMPLATE_STORAGE="${TEMPLATE_STORAGE:-local}"
MEMORY="${MEMORY:-512}"
CORES="${CORES:-2}"
DISK_GB="${DISK_GB:-4}"
NET="${NET:-ip=dhcp}"              # e.g. NET="ip=192.168.178.10/24,gw=192.168.178.1"
PORT="${PORT:-8000}"
TOUCHHUB_VERSION="${TOUCHHUB_VERSION:-latest}"
TOUCHHUB_REPO="${TOUCHHUB_REPO:-mortendnk/TouchHub}"
TOUCHHUB_BUNDLE="${TOUCHHUB_BUNDLE:-}"   # local tar.gz instead of a download
HEALTH_TIMEOUT="${HEALTH_TIMEOUT:-90}"
# Address speakers are given; a DNS name (e.g. http://touchhub.fritz.box:8000)
# follows the container when its IP changes. Empty: the container's LAN IP.
PUBLIC_URL="${PUBLIC_URL:-}"

log()  { printf '\033[1;34m[TouchHub]\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31m[TouchHub] %s\033[0m\n' "$*" >&2; exit 1; }

[[ $(id -u) -eq 0 ]] || fail "run as root on the Proxmox host"
command -v pct >/dev/null || fail "pct not found: this must run on a Proxmox VE host"
case "$PUBLIC_URL" in
  "" | http://*) ;;
  *) fail "PUBLIC_URL must start with http:// (speakers cannot use https), e.g. http://touchhub.fritz.box:$PORT" ;;
esac

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

# --- 1. Obtain and verify the release bundle -------------------------------
if [[ -n "$TOUCHHUB_BUNDLE" ]]; then
  [[ -f "$TOUCHHUB_BUNDLE" ]] || fail "bundle $TOUCHHUB_BUNDLE not found"
  cp "$TOUCHHUB_BUNDLE" "$WORK/bundle.tar.gz"
  if [[ -f "$TOUCHHUB_BUNDLE.sha256" ]]; then
    (cd "$WORK" && awk '{print $1"  bundle.tar.gz"}' "$TOUCHHUB_BUNDLE.sha256" | sha256sum -c -) || fail "checksum mismatch"
    log "local bundle checksum ok"
  else
    log "no $TOUCHHUB_BUNDLE.sha256 next to the bundle, skipping checksum"
  fi
else
  if [[ "$TOUCHHUB_VERSION" == latest ]]; then
    base="https://github.com/$TOUCHHUB_REPO/releases/latest/download"
  else
    base="https://github.com/$TOUCHHUB_REPO/releases/download/$TOUCHHUB_VERSION"
  fi
  arch="$(dpkg --print-architecture 2>/dev/null || echo amd64)"
  asset="touchhub-linux-$arch.tar.gz"
  log "downloading $asset from $base"
  curl -fsSL "$base/$asset" -o "$WORK/bundle.tar.gz"
  curl -fsSL "$base/$asset.sha256" -o "$WORK/bundle.sha256"
  (cd "$WORK" && awk '{print $1"  bundle.tar.gz"}' bundle.sha256 | sha256sum -c -) || fail "checksum mismatch"
  # Releases are signed keyless by the GitHub release workflow (sigstore).
  if command -v cosign >/dev/null && curl -fsSL "$base/$asset.sigstore.json" -o "$WORK/bundle.sigstore.json" 2>/dev/null; then
    cosign verify-blob --bundle "$WORK/bundle.sigstore.json" \
      --certificate-identity-regexp "^https://github.com/$TOUCHHUB_REPO/" \
      --certificate-oidc-issuer https://token.actions.githubusercontent.com \
      "$WORK/bundle.tar.gz" || fail "signature check failed"
    log "signature ok"
  fi
fi

mkdir -p "$WORK/bundle"
tar -xzf "$WORK/bundle.tar.gz" -C "$WORK/bundle"
for f in touchhubd touchhub-cli; do
  [[ -f "$WORK/bundle/$f" ]] || fail "bundle lacks $f"
  chmod 0755 "$WORK/bundle/$f" # archives packed on Windows carry no exec bit
done

# --- 2. Find or create the container --------------------------------------
existing=""
if [[ -n "$CTID" ]] && pct status "$CTID" >/dev/null 2>&1; then
  existing="$CTID"
else
  for id in $(pct list | awk 'NR>1 {print $1}'); do
    # Read the config first: with pipefail, `pct config | grep -q` fails on
    # SIGPIPE exactly when grep finds the line early.
    cfg="$(pct config "$id" 2>/dev/null || true)"
    if grep -qix "hostname: $CT_HOSTNAME" <<<"$cfg"; then existing="$id"; break; fi
  done
  # Any running container that already has TouchHub installed, whatever its
  # hostname: update it instead of creating a second one.
  if [[ -z "$existing" ]]; then
    for id in $(pct list | awk 'NR>1 && $2=="running" {print $1}'); do
      if pct exec "$id" -- test -f /etc/touchhub/config.yaml 2>/dev/null; then existing="$id"; break; fi
    done
  fi
fi

if [[ -n "$existing" ]]; then
  CTID="$existing"
  # Report the container's real hostname, not the default for new ones.
  cfg="$(pct config "$CTID" 2>/dev/null || true)"
  CT_HOSTNAME="$(sed -n 's/^hostname: //p' <<<"$cfg" | head -n1)"
  CT_HOSTNAME="${CT_HOSTNAME:-touchhub}"
  log "updating existing container $CTID ($CT_HOSTNAME), data and config are kept"
  [[ "$(pct status "$CTID")" == "status: running" ]] || pct start "$CTID"
else
  CTID="${CTID:-$(pvesh get /cluster/nextid)}"
  log "creating container $CTID ($CT_HOSTNAME) on $BRIDGE"

  pveam update >/dev/null
  tmpl="$(pveam available --section system | awk '/debian-12-standard/ {print $2}' | sort -V | tail -1)"
  [[ -n "$tmpl" ]] || fail "no Debian 12 template available"
  if ! pveam list "$TEMPLATE_STORAGE" | grep -q "$tmpl"; then
    log "downloading template $tmpl"
    pveam download "$TEMPLATE_STORAGE" "$tmpl" >/dev/null
  fi

  # Bridged networking (not NAT): SSDP/mDNS and the speakers' callbacks need
  # the same layer 2 network.
  pct create "$CTID" "$TEMPLATE_STORAGE:vztmpl/$tmpl" \
    --hostname "$CT_HOSTNAME" --memory "$MEMORY" --cores "$CORES" \
    --rootfs "$STORAGE:$DISK_GB" --net0 "name=eth0,bridge=$BRIDGE,$NET" \
    --unprivileged 1 --features nesting=0 --onboot 1 --ostype debian >/dev/null
  pct start "$CTID"
fi

# --- 3. Wait for the network inside the container -------------------------
log "waiting for network"
for _ in $(seq 1 60); do
  ip="$(pct exec "$CTID" -- sh -c "hostname -I 2>/dev/null | awk '{print \$1}'" || true)"
  [[ -n "$ip" ]] && break
  sleep 2
done
[[ -n "${ip:-}" ]] || fail "container got no IP address"
log "container IP: $ip"

# --- 4. Packages, user, files ----------------------------------------------
if [[ -z "$existing" ]]; then
  log "installing ffmpeg and avahi (this takes a minute)"
  pct exec "$CTID" -- bash -c "export DEBIAN_FRONTEND=noninteractive LC_ALL=C.UTF-8 LANG=C.UTF-8; apt-get update -qq && apt-get install -y -qq --no-install-recommends ffmpeg avahi-daemon ca-certificates curl >/dev/null"
  pct exec "$CTID" -- bash -c "id touchhub >/dev/null 2>&1 || useradd --system --home /var/lib/touchhub --shell /usr/sbin/nologin touchhub"
fi

pct exec "$CTID" -- systemctl stop touchhubd 2>/dev/null || true
pct push "$CTID" "$WORK/bundle/touchhubd" /usr/local/bin/touchhubd --perms 0755
pct push "$CTID" "$WORK/bundle/touchhub-cli" /usr/local/bin/touchhub-cli --perms 0755

cat > "$WORK/touchhubd.service" <<'UNIT'
[Unit]
Description=TouchHub (Bose SoundTouch cloud replacement)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=touchhub
Group=touchhub
ExecStart=/usr/local/bin/touchhubd -config /etc/touchhub/config.yaml
Restart=on-failure
RestartSec=3
UMask=0027
LimitNOFILE=65536
# No capabilities at all: port 8000 needs none.
CapabilityBoundingSet=
AmbientCapabilities=
NoNewPrivileges=yes
# Namespace based hardening (ProtectSystem, PrivateTmp, ...) is left out on
# purpose: it fails with status 226/NAMESPACE in unprivileged LXC containers
# without nesting (D16). The unprivileged container is the sandbox.

[Install]
WantedBy=multi-user.target
UNIT
pct push "$CTID" "$WORK/touchhubd.service" /etc/systemd/system/touchhubd.service

host_tz="$(timedatectl show -p Timezone --value 2>/dev/null || cat /etc/timezone 2>/dev/null || echo UTC)"
if ! pct exec "$CTID" -- test -f /etc/touchhub/config.yaml; then
  cat > "$WORK/config.yaml" <<CFG
# TouchHub configuration. public_url is the address speakers are given
# during migration; leave empty to use the container's LAN address. A DNS
# name (http://touchhub.fritz.box:8000) follows the container when its IP changes.
listen: ":$PORT"
public_url: "$PUBLIC_URL"
data_dir: /var/lib/touchhub
log:
  level: info
  json: false
swupdate:
  firmware_dir: /var/lib/touchhub/firmware
media:
  ffmpeg: /usr/bin/ffmpeg
# Alarms and the nightly backup (03:30) use this time zone.
time_zone: "$host_tz"
# Volume limits for every client (web UI, app, API).
safety:
  max_volume: 100
  max_volume_step: 20
CFG
  pct exec "$CTID" -- mkdir -p /etc/touchhub
  pct push "$CTID" "$WORK/config.yaml" /etc/touchhub/config.yaml --perms 0644
fi

if [[ -n "$existing" && -n "$PUBLIC_URL" ]]; then
  pct exec "$CTID" -- sed -i "s#^public_url:.*#public_url: \"$PUBLIC_URL\"#" /etc/touchhub/config.yaml
  log "public_url set to $PUBLIC_URL; migrate the speakers again so they use it"
fi

# Older installations: add the time zone so alarms do not run in UTC.
pct exec "$CTID" -- bash -c "grep -q '^time_zone:' /etc/touchhub/config.yaml || printf '\ntime_zone: \"%s\"\n' '$host_tz' >> /etc/touchhub/config.yaml"

cat > "$WORK/touchhub.service.xml" <<AVAHI
<?xml version="1.0" standalone='no'?>
<!DOCTYPE service-group SYSTEM "avahi-service.dtd">
<service-group>
  <name replace-wildcards="yes">TouchHub on %h</name>
  <service><type>_touchhub._tcp</type><port>$PORT</port></service>
</service-group>
AVAHI
pct push "$CTID" "$WORK/touchhub.service.xml" /etc/avahi/services/touchhub.service

pct exec "$CTID" -- bash -c "mkdir -p /var/lib/touchhub/firmware && chown -R touchhub:touchhub /var/lib/touchhub && systemctl daemon-reload && systemctl enable --now touchhubd >/dev/null 2>&1 && systemctl restart avahi-daemon"

# --- 5. Wait for health -----------------------------------------------------
log "waiting for http://$ip:$PORT/health"
ok=""
for _ in $(seq 1 "$HEALTH_TIMEOUT"); do
  if pct exec "$CTID" -- curl -fsS "http://127.0.0.1:$PORT/health" >/dev/null 2>&1; then ok=1; break; fi
  sleep 1
done
[[ -n "$ok" ]] || { pct exec "$CTID" -- journalctl -u touchhubd -n 30 --no-pager || true; fail "touchhubd did not become healthy"; }

# The DHCP lease can change while the container boots: report the address
# touchhubd actually resolved, which is the one speakers are given.
public="$(pct exec "$CTID" -- curl -fsS "http://127.0.0.1:$PORT/health" | sed -n 's/.*"public_url":"http:\/\/\([^:"]*\).*/\1/p')"
if [[ -n "$public" && "$public" != "$ip" ]]; then
  log "address changed during setup: $ip -> $public"
  ip="$public"
fi

version="$(pct exec "$CTID" -- /usr/local/bin/touchhubd -version)"
apikey="$(pct exec "$CTID" -- runuser -u touchhub -- /usr/local/bin/touchhub-cli apikey)"
# First admin password for the web UI; an existing one is never replaced.
password="$(pct exec "$CTID" -- runuser -u touchhub -- /usr/local/bin/touchhub-cli password --generate --if-unset)"
cli="pct exec $CTID -- runuser -u touchhub -- /usr/local/bin/touchhub-cli"

# A DNS name of the container that points back at it: speakers given that
# name keep finding TouchHub when the IP changes, no router setting needed.
tip=""
if [[ "$ip" =~ ^[0-9.]+$ ]]; then
  name="$(pct exec "$CTID" -- getent hosts "$ip" 2>/dev/null | awk '{print $2}' | grep -v '\.local$' | head -n1 || true)"
  if [[ -n "$name" && "$name" == *.* ]] && pct exec "$CTID" -- getent ahostsv4 "$name" 2>/dev/null | awk '{print $1}' | grep -qx "$ip"; then
    tip="  Tip: the container is also reachable as $name. Run this script again with
  PUBLIC_URL=http://$name:$PORT in front and migrate the speakers again: they
  then find TouchHub even if its IP address changes.
"
  fi
fi
cat <<DONE

  TouchHub is running.
    Container : $CTID ($CT_HOSTNAME)
    Version   : $version
    URL       : http://$ip:$PORT
    mDNS      : ${CT_HOSTNAME%%.*}.local, service _touchhub._tcp
    API key   : $apikey
    Web login : $password

  Speakers are given this address when they are migrated: reserve it in
  your router (FRITZ!Box: Heimnetz > Netzwerk > Gerät bearbeiten > "Immer die
  gleiche IPv4-Adresse"), or use a DNS name with PUBLIC_URL (see README).
$tip
  CLI on this host:          $cli --help
  Migrate a speaker:         $cli migrate start <speaker-ip>
  CLI from another machine:  touchhub-cli migrate scan --api http://$ip:$PORT --api-key <key> <speaker-ip>

DONE
