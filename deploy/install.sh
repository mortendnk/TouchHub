#!/usr/bin/env bash
# TouchHub: install (or update) on Debian, Ubuntu, Raspberry Pi OS and other
# Debian based systems with systemd. amd64, arm64 and 32-bit ARM (armhf).
#
# Run as root on the machine that should run TouchHub:
#   curl -fsSL https://raw.githubusercontent.com/mortendnk/TouchHub/main/deploy/install.sh | sudo bash
# or with a local release bundle:
#   sudo TOUCHHUB_BUNDLE=/root/touchhub-linux-arm64.tar.gz bash install.sh
#
# Running it again updates the binaries; configuration and data are kept.
set -euo pipefail

PORT="${PORT:-8000}"
TOUCHHUB_VERSION="${TOUCHHUB_VERSION:-latest}"
TOUCHHUB_REPO="${TOUCHHUB_REPO:-mortendnk/TouchHub}"
TOUCHHUB_BUNDLE="${TOUCHHUB_BUNDLE:-}"   # local tar.gz instead of a download
# Address speakers are given; a DNS name (e.g. http://touchhub.fritz.box:8000)
# follows this machine when its IP changes. Empty: this machine's LAN IP.
PUBLIC_URL="${PUBLIC_URL:-}"
HEALTH_TIMEOUT="${HEALTH_TIMEOUT:-90}"

log()  { printf '\033[1;34m[TouchHub]\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31m[TouchHub] %s\033[0m\n' "$*" >&2; exit 1; }

[[ $(id -u) -eq 0 ]] || fail "run as root (sudo)"
case "$PUBLIC_URL" in
  "" | http://*) ;;
  *) fail "PUBLIC_URL must start with http:// (speakers cannot use https), e.g. http://touchhub.fritz.box:$PORT" ;;
esac
command -v systemctl >/dev/null || fail "systemd is needed"
command -v apt-get >/dev/null || fail "this script is for Debian based systems (apt); see the README for Docker"

# Go names the architectures like the release files: amd64, arm64, arm.
case "$(dpkg --print-architecture)" in
  amd64) arch=amd64 ;;
  arm64) arch=arm64 ;;
  armhf) arch=arm ;;
  *) fail "architecture $(dpkg --print-architecture) is not supported (amd64, arm64, armhf)" ;;
esac

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

# --- 1. Packages -------------------------------------------------------------
missing=""
for p in ffmpeg avahi-daemon ca-certificates curl; do
  dpkg -s "$p" >/dev/null 2>&1 || missing="$missing $p"
done
if [[ -n "$missing" ]]; then
  log "installing$missing (this takes a minute)"
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  # shellcheck disable=SC2086 # word splitting of the package list is wanted
  apt-get install -y -qq --no-install-recommends $missing >/dev/null
fi

# --- 2. Obtain and verify the release bundle -------------------------------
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
  asset="touchhub-linux-$arch.tar.gz"
  log "downloading $asset from $base"
  curl -fsSL "$base/$asset" -o "$WORK/bundle.tar.gz" || fail "download failed: $base/$asset"
  curl -fsSL "$base/$asset.sha256" -o "$WORK/bundle.sha256" || fail "download failed: $base/$asset.sha256"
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
done

# --- 3. User, binaries, configuration --------------------------------------
id touchhub >/dev/null 2>&1 || useradd --system --home /var/lib/touchhub --shell /usr/sbin/nologin touchhub

updating=""
[[ -f /etc/touchhub/config.yaml ]] && updating=1

systemctl stop touchhubd 2>/dev/null || true
install -m 0755 "$WORK/bundle/touchhubd" /usr/local/bin/touchhubd
install -m 0755 "$WORK/bundle/touchhub-cli" /usr/local/bin/touchhub-cli

cat > /etc/systemd/system/touchhubd.service <<'UNIT'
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

[Install]
WantedBy=multi-user.target
UNIT

# On a full machine (not a container) the service also gets a read-only
# view of the system; containers without nesting reject this (D16).
if ! systemd-detect-virt --container >/dev/null 2>&1; then
  mkdir -p /etc/systemd/system/touchhubd.service.d
  cat > /etc/systemd/system/touchhubd.service.d/hardening.conf <<'HARD'
[Service]
ProtectSystem=strict
ReadWritePaths=/var/lib/touchhub
ProtectHome=yes
PrivateTmp=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes
HARD
fi

host_tz="$(timedatectl show -p Timezone --value 2>/dev/null || cat /etc/timezone 2>/dev/null || echo UTC)"
if [[ -z "$updating" ]]; then
  mkdir -p /etc/touchhub
  cat > /etc/touchhub/config.yaml <<CFG
# TouchHub configuration. public_url is the address speakers are given
# during migration; leave empty to use this machine's LAN address. A DNS
# name (http://touchhub.fritz.box:8000) follows the machine when its IP changes.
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
  chmod 0644 /etc/touchhub/config.yaml
else
  port_in_config="$(sed -n 's/^listen: *"*:\([0-9]*\)"*/\1/p' /etc/touchhub/config.yaml | head -n1)"
  PORT="${port_in_config:-$PORT}"
  if [[ -n "$PUBLIC_URL" ]]; then
    sed -i "s#^public_url:.*#public_url: \"$PUBLIC_URL\"#" /etc/touchhub/config.yaml
    log "public_url set to $PUBLIC_URL; migrate the speakers again so they use it"
  fi
fi

if [[ -d /etc/avahi/services ]]; then
  cat > /etc/avahi/services/touchhub.service <<AVAHI
<?xml version="1.0" standalone='no'?>
<!DOCTYPE service-group SYSTEM "avahi-service.dtd">
<service-group>
  <name replace-wildcards="yes">TouchHub on %h</name>
  <service><type>_touchhub._tcp</type><port>$PORT</port></service>
</service-group>
AVAHI
  systemctl restart avahi-daemon 2>/dev/null || true
fi

mkdir -p /var/lib/touchhub/firmware
chown -R touchhub:touchhub /var/lib/touchhub
systemctl daemon-reload
systemctl enable touchhubd >/dev/null 2>&1
systemctl restart touchhubd

# --- 4. Wait for health -----------------------------------------------------
log "waiting for touchhubd"
ok=""
for _ in $(seq 1 "$HEALTH_TIMEOUT"); do
  if curl -fsS "http://127.0.0.1:$PORT/health" >/dev/null 2>&1; then ok=1; break; fi
  sleep 1
done
[[ -n "$ok" ]] || { journalctl -u touchhubd -n 30 --no-pager || true; fail "touchhubd did not become healthy"; }

# The address touchhubd resolved is the one speakers are given.
ip="$(curl -fsS "http://127.0.0.1:$PORT/health" | sed -n 's/.*"public_url":"http:\/\/\([^:"]*\).*/\1/p')"
[[ -n "$ip" ]] || ip="$(hostname -I | awk '{print $1}')"

version="$(/usr/local/bin/touchhubd -version)"
cli="sudo -u touchhub touchhub-cli"

# A DNS name of this machine that points back at it: speakers given that
# name keep finding TouchHub when the IP changes, no router setting needed.
tip=""
if [[ "$ip" =~ ^[0-9.]+$ ]]; then
  name="$(getent hosts "$ip" | awk '{print $2}' | grep -v '\.local$' | head -n1 || true)"
  if [[ -n "$name" && "$name" == *.* ]] && getent ahostsv4 "$name" | awk '{print $1}' | grep -qx "$ip"; then
    tip="  Tip: this machine is also reachable as $name. Run the install command again with
  PUBLIC_URL=http://$name:$PORT before 'bash' (curl ... | sudo PUBLIC_URL=http://$name:$PORT bash)
  and speakers find TouchHub even if its IP address changes.
"
  fi
fi

if [[ -n "$updating" ]]; then
  cat <<DONE

  TouchHub updated.
    Version : $version
    URL     : http://$ip:$PORT

$tip
DONE
  exit 0
fi

apikey="$(runuser -u touchhub -- /usr/local/bin/touchhub-cli apikey)"
# First admin password for the web UI; an existing one is never replaced.
password="$(runuser -u touchhub -- /usr/local/bin/touchhub-cli password --generate --if-unset)"
cat <<DONE

  TouchHub is running.
    Version   : $version
    URL       : http://$ip:$PORT
    mDNS      : $(hostname).local, service _touchhub._tcp
    API key   : $apikey
    Web login : $password

  Speakers are given this address when they are migrated: reserve it in
  your router (FRITZ!Box: Heimnetz > Netzwerk > Gerät bearbeiten > "Immer die
  gleiche IPv4-Adresse"), or use a DNS name with PUBLIC_URL (see README).
$tip
  CLI:              $cli --help
  Migrate a speaker: $cli migrate start <speaker-ip>
  Update:           run this script again

DONE
