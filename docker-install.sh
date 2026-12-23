#!/bin/sh
set -e

has() { command -v "$1" >/dev/null 2>&1; }

pkg() {
  if has apt-get; then apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y "$@"
  elif has dnf; then dnf install -y "$@"
  elif has yum; then yum install -y "$@"
  elif has apk; then apk add --no-cache "$@"
  elif has pacman; then pacman -Sy --noconfirm "$@"
  elif has zypper; then zypper --non-interactive install "$@"
  else echo "Unsupported system"; exit 1
  fi
}

install_docker() {
  if has apk; then pkg docker docker-cli-compose
  elif has pacman; then pkg docker docker-compose
  elif has zypper; then pkg docker docker-compose
  elif grep -qiE '^ID="?(rocky|almalinux|ol)"?$' /etc/os-release; then
    pkg dnf-plugins-core
    dnf config-manager --add-repo https://download.docker.com/linux/centos/docker-ce.repo
    pkg docker-ce docker-ce-cli containerd.io docker-compose-plugin
  else curl -fsSL https://get.docker.com | sh
  fi
}

# The script is usually piped into sh, so the answer comes from the terminal itself.
ask_port() {
  PORT=""
  (: </dev/tty) 2>/dev/null || return 0
  while :; do
    printf 'Panel port [Enter = default 2053, or keep the current one]: ' >/dev/tty
    read -r PORT </dev/tty || PORT=""
    case $PORT in
      "") return 0 ;;
      *[!0-9]* | 0* | ??????*) ;;
      *) [ "$PORT" -le 65535 ] && return 0 ;;
    esac
    echo "Enter a number from 1 to 65535." >/dev/tty
  done
}

# The panel only drops a file; this host unit is what runs the fixed update command.
watch_updates() {
  has systemctl && [ -d /run/systemd/system ] || return 0
  cat >/etc/systemd/system/void-update.service <<UNIT
[Unit]
Description=Update Void Security 13
[Service]
Type=oneshot
Environment=HOME=$HOME
ExecStartPre=/bin/rm -f $DIR/db/update-request
ExecStart=/bin/sh -c 'curl -fsSL https://raw.githubusercontent.com/Void-Security-13/Xray-Panel/v3.3.1-void/docker-install.sh | sh'
UNIT
  cat >/etc/systemd/system/void-update.path <<UNIT
[Unit]
Description=Watch for a Void Security 13 update request
[Path]
PathExists=$DIR/db/update-request
[Install]
WantedBy=multi-user.target
UNIT
  rm -f db/update-request
  systemctl daemon-reload && systemctl enable --now void-update.path && touch db/.self-update
}

random() { tr -dc 'a-z0-9' </dev/urandom | head -c "$1"; }

xui() { docker compose run --rm --no-deps --entrypoint /app/x-ui 3xui "$@"; }

main() {
  [ "$(id -u)" -eq 0 ] || { echo "Run as root"; exit 1; }
  has git && has curl || pkg git curl ca-certificates
  has docker && docker compose version >/dev/null 2>&1 || install_docker
  if has systemctl; then systemctl enable --now docker
  elif has rc-service; then rc-update add docker default; rc-service docker start; sleep 5
  fi
  # A separate folder, so a database written by the newer panel is never reused.
  DIR="$HOME/Xray-Panel-331"
  if [ -d "$DIR/.git" ]; then git -C "$DIR" pull --ff-only
  else git clone --depth 1 -b v3.3.1-void https://github.com/Void-Security-13/Xray-Panel.git "$DIR"
  fi
  cd "$DIR"
  for keep in cert acme; do
    if [ -d "$HOME/Xray-Panel/$keep" ] && [ ! -d "$keep" ]; then cp -a "$HOME/Xray-Panel/$keep" "$keep"; fi
  done
  ask_port
  docker compose pull 3xui || docker compose build 3xui
  docker rm -f 3xui_app >/dev/null 2>&1 || true
  LOGIN=""
  if [ ! -f db/x-ui.db ]; then
    USERNAME=$(random 10); PASSWORD=$(random 16); BASE=$(random 16)
    xui setting -username "$USERNAME" -password "$PASSWORD" -webBasePath "/$BASE/" -port "${PORT:-2053}"
    SCHEME=http
    HOST=$(curl -4 -s -m 10 https://ifconfig.me || echo SERVER_IP)
    for crt in cert/*/fullchain.pem; do
      [ -f "$crt" ] && [ -f "${crt%/*}/privkey.pem" ] || continue
      NAME=$(basename "${crt%/*}")
      xui cert -webCert "/root/cert/$NAME/fullchain.pem" -webCertKey "/root/cert/$NAME/privkey.pem"
      SCHEME=https
      if [ "$NAME" != ip ]; then HOST=$NAME; fi
      break
    done
    LOGIN="URL:      $SCHEME://$HOST:${PORT:-2053}/$BASE/
Username: $USERNAME
Password: $PASSWORD"
  elif [ -n "$PORT" ]; then
    xui setting -port "$PORT"
  fi
  docker compose up -d --no-build
  watch_updates
  printf '#!/bin/sh\nexec docker exec -it 3xui_app x-ui "$@"\n' > /usr/local/bin/void && chmod +x /usr/local/bin/void
  echo "Done. Type void for the menu."
  if [ -n "$LOGIN" ]; then echo "$LOGIN"; fi
}

main </dev/null
