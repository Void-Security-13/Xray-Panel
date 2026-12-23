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

# An existing 3x-ui (Sanaei) is moved over with its database: users, inbounds,
# panel address, subscription and API tokens. Its own files are never changed.
SUPPORTED=3.3.1

stop_here() {
  echo "$1" >&2
  echo "Your current panel was not changed." >&2
  exit 1
}

find_old() {
  OLD=""
  [ ! -f "$DIR/db/x-ui.db" ] || return 0
  if has docker && docker inspect 3xui_app >/dev/null 2>&1; then
    OLD_DB=$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/etc/x-ui"}}{{.Source}}{{end}}{{end}}' 3xui_app)
    case $OLD_DB in "$DIR/db" | "$HOME/Xray-Panel/db") return 0 ;; esac
    OLD=docker
    [ -f "$OLD_DB/x-ui.db" ] || stop_here "Found a 3x-ui container, but not its SQLite database."
    OLD_VERSION=$(docker exec 3xui_app /app/x-ui -v 2>/dev/null) || stop_here "Start your current panel first, so its version can be checked."
    [ "$(docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' 3xui_app | grep -c '^XUI_DB_TYPE=postgres')" = 0 ] || stop_here "Your panel uses PostgreSQL; automatic moving supports SQLite only."
  elif [ -x /usr/local/x-ui/x-ui ]; then
    OLD=native
    OLD_DB=/etc/x-ui
    ! grep -qs '^XUI_DB_TYPE=.\?postgres' /etc/default/x-ui /etc/conf.d/x-ui /etc/sysconfig/x-ui || stop_here "Your panel uses PostgreSQL; automatic moving supports SQLite only."
    [ -f "$OLD_DB/x-ui.db" ] || stop_here "Found 3x-ui, but not $OLD_DB/x-ui.db."
    OLD_VERSION=$(/usr/local/x-ui/x-ui -v 2>/dev/null) || OLD_VERSION=""
  else return 0
  fi
  OLD_VERSION=${OLD_VERSION#v}
  # A newer database can hold settings this version does not understand.
  [ -n "$OLD_VERSION" ] && [ "$(printf '%s\n%s\n' "$OLD_VERSION" "$SUPPORTED" | sort -V | tail -n 1)" = "$SUPPORTED" ] ||
    stop_here "Your 3x-ui is version ${OLD_VERSION:-unknown}; only $SUPPORTED and older can be moved safely."
}

confirm_move() {
  (: </dev/tty) 2>/dev/null || stop_here "An existing 3x-ui was found; run this from a terminal to confirm moving it."
  printf '3x-ui %s found. Move it to Void Security 13 with all its data? It stops for a few seconds. [y/N]: ' "$OLD_VERSION" >/dev/tty
  read -r ANSWER </dev/tty || ANSWER=""
  case $ANSWER in [yY]*) ;; *) stop_here "Cancelled." ;; esac
}

# Keeps certificates and extra geo files at the paths the old panel used.
old_mounts() {
  {
    echo "services:"
    echo "  3xui:"
    echo "    volumes:"
    echo "      - $DIR/db/:/etc/x-ui/"
    for d in /root/cert /root/.acme.sh /etc/letsencrypt; do
      if [ -d "$d" ]; then echo "      - $d:$d"; fi
    done
    if [ "$OLD" = docker ]; then
      docker inspect -f '{{range .Mounts}}{{if ne .Destination "/etc/x-ui"}}{{.Source}}:{{.Destination}}{{println}}{{end}}{{end}}' 3xui_app |
        while IFS= read -r m; do
          case ${m#*:} in "" | /root/cert | /root/cert/ | /root/.acme.sh | /root/.acme.sh/ | /etc/letsencrypt) ;; *) echo "      - $m" ;; esac
        done
    else
      for f in /usr/local/x-ui/bin/*.dat; do
        case ${f##*/} in geoip.dat | geosite.dat | geoip_IR.dat | geosite_IR.dat | '*.dat') ;; *) echo "      - $f:/app/bin/${f##*/}" ;; esac
      done
    fi
  } >docker-compose.override.yml
}

stop_old() {
  if [ "$OLD" = docker ]; then
    docker stop 3xui_app >/dev/null
    docker rename 3xui_app 3xui_app_old
  elif has systemctl; then systemctl stop x-ui
  else rc-service x-ui stop
  fi
}

# Runs when anything fails after the old panel was stopped.
restore_old() {
  echo "The new panel did not start; bringing your old panel back." >&2
  docker rm -f 3xui_app >/dev/null 2>&1 || true
  rm -f db/x-ui.db db/x-ui.db-wal db/x-ui.db-shm docker-compose.override.yml
  if [ "$OLD" = docker ]; then
    docker rename 3xui_app_old 3xui_app
    docker start 3xui_app >/dev/null
  elif has systemctl; then systemctl start x-ui
  else rc-service x-ui start
  fi
}

move_data() {
  trap restore_old EXIT
  stop_old
  mkdir -p db
  for f in "$OLD_DB"/x-ui.db*; do cp -p "$f" db/; done
}

panel_answers() {
  PANEL=$(xui setting -show true 2>/dev/null | sed -n 's/^port: *//p')
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12; do
    sleep 5
    [ "$(docker inspect -f '{{.State.Running}}:{{.RestartCount}}' 3xui_app 2>/dev/null)" = "true:0" ] || return 1
    for scheme in http https; do
      if curl -sk -m 5 -o /dev/null "$scheme://127.0.0.1:${PANEL:-2053}/"; then return 0; fi
    done
  done
  return 1
}

# Only disables the old panel's autostart; it stays on disk as the way back.
finish_move() {
  trap - EXIT
  if [ "$OLD" = docker ]; then docker update --restart=no 3xui_app_old >/dev/null
  elif has systemctl; then systemctl disable x-ui >/dev/null 2>&1 || true
  else rc-update del x-ui >/dev/null 2>&1 || true
  fi
  echo "Moved. Log in at the same address with the same username and password."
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
  find_old
  if [ -n "$OLD" ]; then PORT=""; confirm_move; else ask_port; fi
  # Downloaded before the old panel stops, to keep the downtime short.
  docker compose pull 3xui || docker compose build 3xui
  if [ -n "$OLD" ]; then
    old_mounts
    move_data
  else
    docker rm -f 3xui_app >/dev/null 2>&1 || true
  fi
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
  if [ -n "$OLD" ]; then
    panel_answers || exit 1
    finish_move
  fi
  watch_updates
  printf '#!/bin/sh\nexec docker exec -it 3xui_app x-ui "$@"\n' > /usr/local/bin/void && chmod +x /usr/local/bin/void
  echo "Done. Type void for the menu."
  if [ -n "$LOGIN" ]; then echo "$LOGIN"; fi
}

main </dev/null
