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

# The script is usually piped into sh, so answers come from the terminal itself.
# Without a terminal every question gets its default.
tty() { (: </dev/tty) 2>/dev/null; }

say() { if tty; then printf '%s\n' "$1" >/dev/tty; fi; }

# ask PROMPT DEFAULT: the answer is left in ANSWER.
ask() {
  ANSWER=""
  if tty; then
    printf '%s' "$1" >/dev/tty
    read -r ANSWER </dev/tty || ANSWER=""
  fi
  ANSWER=${ANSWER:-$2}
}

valid_port() {
  case $1 in "" | *[!0-9]* | 0* | ??????*) return 1 ;; esac
  [ "$1" -le 65535 ]
}

ask_database() {
  PG="" DSN=""
  say ""
  say "=== Database ==="
  say "  1) SQLite     (default, recommended for < 500 clients)"
  say "  2) PostgreSQL (recommended for many clients or nodes)"
  ask "Choose [1]: " 1
  [ "$ANSWER" = 2 ] || return 0
  say "  1) Install PostgreSQL on this server (recommended)"
  say "  2) Use an existing PostgreSQL server (enter DSN)"
  ask "Choose [1]: " 1
  if [ "$ANSWER" != 2 ]; then
    PG=local
    PG_PASS=$(random 24)
    DSN="postgres://xui:$PG_PASS@127.0.0.1:5432/xui?sslmode=disable"
    return 0
  fi
  PG=external
  while [ -z "$DSN" ]; do
    ask "PostgreSQL DSN (postgres://user:pass@host:port/dbname?sslmode=disable): " ""
    DSN=$ANSWER
  done
}

ask_port() {
  PORT=2053
  ask "Would you like to set the panel port yourself? (otherwise 2053) [y/n]: " n
  case $ANSWER in [yY]*) ;; *) return 0 ;; esac
  while :; do
    ask "Panel port: " 2053
    if valid_port "$ANSWER"; then PORT=$ANSWER; return 0; fi
    say "Enter a number from 1 to 65535."
  done
}

# docker-compose.override.yml holds what only this server needs.
write_override() {
  [ -n "$PG$VOLUMES" ] || return 0
  {
    echo "services:"
    echo "  3xui:"
    if [ -n "$PG" ]; then
      echo "    environment:"
      echo "      XUI_DB_TYPE: postgres"
      printf "      XUI_DB_DSN: '%s'\n" "$(printf '%s' "$DSN" | sed "s/'/''/g; s/\\\$/\$\$/g")"
    fi
    if [ -n "$VOLUMES" ]; then
      echo "    volumes:"
      printf '%s' "$VOLUMES"
    fi
    if [ "$PG" = local ]; then
      echo "  postgres:"
      echo "    environment:"
      echo "      POSTGRES_PASSWORD: $PG_PASS"
      echo "    ports:"
      echo '      - "127.0.0.1:5432:5432"'
    fi
  } >docker-compose.override.yml
  chmod 600 docker-compose.override.yml
}

start_database() {
  [ "$PG" = local ] || return 0
  echo "COMPOSE_PROFILES=postgres" >.env
  docker compose up -d postgres
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do
    if docker compose exec -T postgres pg_isready -h 127.0.0.1 -U xui >/dev/null 2>&1; then return 0; fi
    sleep 2
  done
  echo "PostgreSQL did not start; is port 5432 already in use?" >&2
  exit 1
}

port_busy() { has ss && ss -ltn 2>/dev/null | awk '{print $4}' | grep -q ":$1\$"; }

# issue_cert NAME acme-arguments...: certificate lands in cert/NAME and renews itself.
issue_cert() {
  NAME=$1
  shift
  pkg socat cron openssl >/dev/null 2>&1 || pkg socat cronie openssl >/dev/null 2>&1 || true
  if has systemctl; then systemctl enable --now cron >/dev/null 2>&1 || systemctl enable --now crond >/dev/null 2>&1 || true; fi
  ACME="$HOME/.acme.sh/acme.sh"
  [ -x "$ACME" ] || curl -fsSL https://get.acme.sh | sh >/dev/null 2>&1 || return 1
  ask "Port to use for ACME HTTP-01 listener (default 80): " 80
  WEBPORT=$ANSWER
  valid_port "$WEBPORT" || WEBPORT=80
  while port_busy "$WEBPORT"; do
    ask "Port $WEBPORT is in use. Enter another one (empty to skip SSL): " ""
    valid_port "$ANSWER" || return 1
    WEBPORT=$ANSWER
  done
  [ "$WEBPORT" = 80 ] || say "Let's Encrypt still connects on port 80: forward it to $WEBPORT."
  "$ACME" --issue "$@" --standalone --server letsencrypt --httpport "$WEBPORT" --force || return 1
  mkdir -p "cert/$NAME"
  # The reload fails on a first install, before the container exists.
  "$ACME" --installcert -d "$2" --key-file "$DIR/cert/$NAME/privkey.pem" \
    --fullchain-file "$DIR/cert/$NAME/fullchain.pem" --reloadcmd "docker restart 3xui_app" || true
  [ -s "cert/$NAME/privkey.pem" ] && [ -s "cert/$NAME/fullchain.pem" ] || return 1
  chmod 600 "cert/$NAME/privkey.pem"
}

use_cert() { xui cert -webCert "$1" -webCertKey "$2"; SCHEME=https; }

mount_path() {
  d=$(dirname "$1")
  # A whole system folder would hide the container's own, so only the file then.
  case $d in
    /etc/letsencrypt/*) d=/etc/letsencrypt ;;
    /root/?*) ;;
    *) d=$1 ;;
  esac
  case $VOLUMES in
    *"- $d:$d:ro"*) ;;
    *) VOLUMES="$VOLUMES      - $d:$d:ro
" ;;
  esac
}

ask_file() {
  while :; do
    ask "$1" ""
    case $ANSWER in /*) if [ -s "$ANSWER" ]; then return 0; fi ;; esac
    tty || return 1
    say "Enter the full path of an existing file."
  done
}

setup_ssl() {
  SCHEME=http
  # Certificates already in cert/ are reused without asking.
  for crt in cert/*/fullchain.pem; do
    [ -f "$crt" ] && [ -f "${crt%/*}/privkey.pem" ] || continue
    NAME=$(basename "${crt%/*}")
    use_cert "/root/cert/$NAME/fullchain.pem" "/root/cert/$NAME/privkey.pem"
    if [ "$NAME" != ip ]; then HOST=$NAME; fi
    return 0
  done
  tty || return 0
  say ""
  say "=== SSL certificate ==="
  say "  1) Let's Encrypt for a domain (90 days, renews itself)"
  say "  2) Let's Encrypt for the IP address (6 days, renews itself)"
  say "  3) Your own certificate files"
  say "  4) Skip SSL (only behind a reverse proxy or SSH tunnel)"
  say "Options 1 and 2 need port 80 open."
  ask "Choose an option (default 2 for IP): " 2
  case $ANSWER in
    1)
      DOMAIN=""
      while [ -z "$DOMAIN" ]; do
        ask "Please enter your domain name: " ""
        case $ANSWER in *[!A-Za-z0-9.-]*) ;; *.*) DOMAIN=$ANSWER ;; esac
      done
      if issue_cert "$DOMAIN" -d "$DOMAIN"; then
        use_cert "/root/cert/$DOMAIN/fullchain.pem" "/root/cert/$DOMAIN/privkey.pem"
        HOST=$DOMAIN
      else say "Certificate failed; the panel stays on HTTP."
      fi ;;
    3)
      ask "Domain the certificate was issued for: " "$HOST"
      DOMAIN=$ANSWER
      ask_file "Certificate path (.crt / fullchain): " && CRT=$ANSWER && ask_file "Private key path (.key / privkey): " || return 0
      KEY=$ANSWER
      mount_path "$CRT"
      mount_path "$KEY"
      write_override
      use_cert "$CRT" "$KEY"
      HOST=$DOMAIN ;;
    4)
      ask "Bind the panel to 127.0.0.1 only? [y/N]: " n
      case $ANSWER in
        [yY]*)
          xui setting -listenIP 127.0.0.1
          say "Open it through a tunnel: ssh -L 2222:127.0.0.1:$PORT root@$HOST then http://localhost:2222/"
          HOST=127.0.0.1 ;;
      esac ;;
    *)
      if issue_cert ip -d "$HOST" --certificate-profile shortlived --days 6; then
        use_cert /root/cert/ip/fullchain.pem /root/cert/ip/privkey.pem
      else say "Certificate failed; the panel stays on HTTP. Check that port 80 is open."
      fi ;;
  esac
}

first_setup() {
  USERNAME=$(random 10); PASSWORD=$(random 16); BASE=$(random 16)
  VOLUMES=""
  ask_database
  ask_port
  write_override
  start_database
  xui setting -username "$USERNAME" -password "$PASSWORD" -webBasePath "/$BASE/" -port "$PORT"
  HOST=$(curl -4 -s -m 10 https://ifconfig.me || echo SERVER_IP)
  setup_ssl
  TOKEN=$(xui setting -getApiToken true 2>/dev/null | tr -d '\r' | sed -n 's/^apiToken: *//p')
  touch db/.installed
  case $PG in local) DB="PostgreSQL (this server)" ;; external) DB="PostgreSQL (external)" ;; *) DB=SQLite ;; esac
  LOGIN="URL:       $SCHEME://$HOST:$PORT/$BASE/
Username:  $USERNAME
Password:  $PASSWORD
Database:  $DB
API Token: $TOKEN"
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
  [ ! -f "$DIR/db/x-ui.db" ] && [ ! -f "$DIR/db/.installed" ] || return 0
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

xui() { docker compose run --rm -T --no-deps --entrypoint /app/x-ui 3xui "$@"; }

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
  if [ -n "$OLD" ]; then confirm_move; fi
  # Downloaded before the old panel stops, to keep the downtime short.
  docker compose pull 3xui || docker compose build 3xui
  if [ -n "$OLD" ]; then
    old_mounts
    move_data
  else
    docker rm -f 3xui_app >/dev/null 2>&1 || true
  fi
  LOGIN=""
  if [ -z "$OLD" ] && [ ! -f db/x-ui.db ] && [ ! -f db/.installed ]; then
    mkdir -p db
    first_setup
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
