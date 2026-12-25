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

# What this server's own PostgreSQL adds to the one in docker-compose.yml.
postgres_service() {
  echo "  postgres:"
  if [ -n "$PG_MAJOR" ]; then
    # A moved database: the name and version must not collide with the old server's.
    echo "    image: postgres:$PG_MAJOR-alpine"
    echo "    container_name: void_postgres"
  fi
  echo "    environment:"
  echo "      POSTGRES_PASSWORD: $PG_PASS"
  if [ -n "$PG_MAJOR" ]; then echo "      PGDATA: /var/lib/postgresql/data"; fi
  echo "    ports:"
  echo "      - \"127.0.0.1:${PG_PORT:-5432}:5432\""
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
    if [ "$PG" = local ]; then postgres_service; fi
  } >docker-compose.override.yml
  chmod 600 docker-compose.override.yml
}

start_database() {
  [ "$PG" = local ] || return 0
  echo "COMPOSE_PROFILES=postgres" >.env
  docker compose up -d postgres
  for _ in $(seq 1 60); do
    if docker compose exec -T postgres pg_isready -h 127.0.0.1 -U xui >/dev/null 2>&1; then return 0; fi
    sleep 2
  done
  echo "PostgreSQL did not start; is port ${PG_PORT:-5432} already in use?" >&2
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

stop_here() {
  echo "$1" >&2
  echo "Your current panel was not changed." >&2
  exit 1
}

# The PostgreSQL settings the native 3x-ui service was started with.
env_value() {
  for f in /etc/default/x-ui /etc/conf.d/x-ui /etc/sysconfig/x-ui; do
    if [ -f "$f" ]; then sed -n "s/^\(export \)\{0,1\}$1=//p" "$f"; fi
  done | tail -n 1 | tr -d '\r' | sed "s/^\"\(.*\)\"\$/\1/; s/^'\(.*\)'\$/\1/"
}

container_env() {
  docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' 3xui_app | sed -n "s/^$1=//p" | tail -n 1
}

is_postgres() {
  case $(printf '%s' "$1" | tr 'A-Z' 'a-z' | tr -d ' ') in postgres | postgresql | pg) return 0 ;; esac
  return 1
}

find_old() {
  OLD="" OLD_DSN=""
  [ ! -f "$DIR/db/x-ui.db" ] && [ ! -f "$DIR/db/.installed" ] || return 0
  if has docker && docker inspect 3xui_app >/dev/null 2>&1; then
    OLD_DB=$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/etc/x-ui"}}{{.Source}}{{end}}{{end}}' 3xui_app)
    case $OLD_DB in "$DIR/db" | "$HOME/Xray-Panel/db") return 0 ;; esac
    OLD=docker
    if is_postgres "$(container_env XUI_DB_TYPE)"; then
      OLD_DSN=$(container_env XUI_DB_DSN)
      [ -n "$OLD_DSN" ] || stop_here "Your panel uses PostgreSQL, but its XUI_DB_DSN was not found."
    else
      [ -f "$OLD_DB/x-ui.db" ] || stop_here "Found a 3x-ui container, but not its SQLite database."
    fi
    OLD_VERSION=$(docker exec 3xui_app /app/x-ui -v 2>/dev/null) || OLD_VERSION=""
  elif [ -x /usr/local/x-ui/x-ui ]; then
    OLD=native
    OLD_DB=/etc/x-ui
    if is_postgres "$(env_value XUI_DB_TYPE)"; then
      OLD_DSN=$(env_value XUI_DB_DSN)
      [ -n "$OLD_DSN" ] || stop_here "Your panel uses PostgreSQL, but its XUI_DB_DSN was not found."
    else
      [ -f "$OLD_DB/x-ui.db" ] || stop_here "Found 3x-ui, but not $OLD_DB/x-ui.db."
    fi
    OLD_VERSION=$(/usr/local/x-ui/x-ui -v 2>/dev/null) || OLD_VERSION=""
  else return 0
  fi
  OLD_VERSION=${OLD_VERSION#v}
}

confirm_move() {
  (: </dev/tty) 2>/dev/null || stop_here "An existing 3x-ui was found; run this from a terminal to confirm moving it."
  echo "3x-ui ${OLD_VERSION:-(unknown version)} found. Features that only newer 3x-ui versions have will not work here." >/dev/tty
  printf 'Move it to Void Security 13 with its data? It stops for a short while. [y/N]: ' >/dev/tty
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
    if [ -n "$OLD_DSN" ]; then
      echo "    environment:"
      echo "      XUI_DB_TYPE: postgres"
      echo "      XUI_DB_DSN: '$DSN'"
      postgres_service
    fi
  } >docker-compose.override.yml
  chmod 600 docker-compose.override.yml
}

# Runs a PostgreSQL client tool where the old panel's database address works.
old_pg() {
  image=$1
  shift
  sock=""
  if [ "$PG_NET" = host ] && [ -d /var/run/postgresql ]; then sock="-v /var/run/postgresql:/var/run/postgresql"; fi
  # shellcheck disable=SC2086
  docker run --rm --network "$PG_NET" $sock -e PGCONNECT_TIMEOUT=10 "postgres:$image-alpine" "$@"
}

# Everything that can fail harmlessly happens here, while the old panel still runs.
prepare_postgres() {
  PG_NET=host
  if [ "$OLD" = docker ]; then
    PG_NET=$(docker inspect -f '{{.HostConfig.NetworkMode}}' 3xui_app)
    case $PG_NET in default) PG_NET=bridge ;; esac
  fi
  num=$(old_pg 16 psql "$OLD_DSN" -Atc 'show server_version_num') || stop_here "Could not connect to your panel's PostgreSQL database."
  PG_MAJOR=$((num / 10000))
  if [ "$PG_MAJOR" -lt 16 ]; then PG_MAJOR=16; fi
  docker pull -q "postgres:$PG_MAJOR-alpine" >/dev/null || stop_here "Could not download PostgreSQL."
  PG=local
  PG_PASS=$(random 24)
  PG_PORT=5432
  while port_busy "$PG_PORT"; do PG_PORT=$((PG_PORT + 1)); done
  DSN="postgres://xui:$PG_PASS@127.0.0.1:$PG_PORT/xui?sslmode=disable"
}

# The data is copied into this panel's own PostgreSQL; the old database is only read.
copy_postgres() {
  # Data left by an earlier attempt is set aside, never overwritten.
  if [ -e pgdata ]; then mv pgdata "pgdata.previous.$$"; fi
  start_database
  (umask 077 && old_pg "$PG_MAJOR" pg_dump --no-owner --no-privileges "$OLD_DSN" >db/move.sql)
  docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 -U xui -d xui <db/move.sql >/dev/null
  rm -f db/move.sql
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
  if [ -n "$OLD_DSN" ]; then
    docker rm -f void_postgres >/dev/null 2>&1 || true
    rm -rf pgdata
    rm -f db/move.sql .env
  fi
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
  if [ -n "$OLD_DSN" ]; then copy_postgres
  else
    for f in "$OLD_DB"/x-ui.db*; do cp -p "$f" db/; done
  fi
}

panel_answers() {
  PANEL=$(xui setting -show true 2>/dev/null | sed -n 's/^port: *//p')
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12; do
    sleep 5
    [ "$(docker inspect -f '{{.State.Running}}:{{.RestartCount}}' 3xui_app 2>/dev/null)" = "true:0" ] || return 1
    docker exec 3xui_app pgrep -f xray-linux >/dev/null 2>&1 || continue
    for scheme in http https; do
      if curl -sk -m 5 -o /dev/null "$scheme://127.0.0.1:${PANEL:-2053}/"; then return 0; fi
    done
  done
  return 1
}

# Only disables the old panel's autostart; it stays on disk as the way back.
finish_move() {
  trap - EXIT
  # Marks the folder as set up, so a later run does not move the old panel again.
  touch db/.installed
  if [ "$OLD" = docker ]; then docker update --restart=no 3xui_app_old >/dev/null
  elif has systemctl; then systemctl disable x-ui >/dev/null 2>&1 || true
  else rc-update del x-ui >/dev/null 2>&1 || true
  fi
  echo "Moved. Log in at the same address with the same username and password."
}

# Shown as the progress bar of an update started from the panel.
progress() { if [ -d "$DIR/db" ]; then echo "$1" >"$DIR/db/update-status"; fi; }

report_failure() { code=$?; [ "$code" = 0 ] || progress failed; }

random() { tr -dc 'a-z0-9' </dev/urandom | head -c "$1"; }

xui() { docker compose run --rm -T --no-deps --entrypoint /app/x-ui 3xui "$@"; }

main() {
  [ "$(id -u)" -eq 0 ] || { echo "Run as root"; exit 1; }
  has git && has curl || pkg git curl ca-certificates
  has docker && docker compose version >/dev/null 2>&1 || install_docker
  if has systemctl; then systemctl enable --now docker
  elif has rc-service; then rc-update add docker default; rc-service docker start; sleep 5
  fi
  PG="" PG_MAJOR="" PG_PORT=""
  # Its own folder, so a database from another install is never reused by accident.
  DIR="$HOME/void-panel"
  # Earlier installs keep the folder they already use.
  if [ -d "$HOME/Xray-Panel-331" ]; then DIR="$HOME/Xray-Panel-331"; fi
  trap report_failure EXIT
  progress 15
  # Not a pull: it fails for good once the branch's history has been rewritten.
  # --keep moves to the new files and still refuses to overwrite local edits.
  if [ -d "$DIR/.git" ]; then
    git -C "$DIR" fetch --depth 1 origin v3.3.1-void
    git -C "$DIR" reset -q --keep FETCH_HEAD
  else git clone --depth 1 -b v3.3.1-void https://github.com/Void-Security-13/Xray-Panel.git "$DIR"
  fi
  cd "$DIR"
  for keep in cert acme; do
    if [ -d "$HOME/Xray-Panel/$keep" ] && [ ! -d "$keep" ]; then cp -a "$HOME/Xray-Panel/$keep" "$keep"; fi
  done
  find_old
  if [ -n "$OLD" ]; then confirm_move; fi
  # Downloaded before the old panel stops, to keep the downtime short.
  progress 25
  docker compose pull 3xui || docker compose build 3xui
  progress 75
  if [ -n "$OLD" ]; then
    if [ -n "$OLD_DSN" ]; then prepare_postgres; fi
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
  progress 95
  if [ -n "$OLD" ]; then
    panel_answers || exit 1
    finish_move
  fi
  watch_updates
  sed "s|@DIR@|$DIR|" void.sh >/usr/local/bin/void.new && chmod +x /usr/local/bin/void.new && mv /usr/local/bin/void.new /usr/local/bin/void
  progress 100
  trap - EXIT
  echo "Done. Type void for the menu."
  if [ -n "$LOGIN" ]; then echo "$LOGIN"; fi
}

# The void menu sources this file for its helpers. An "if", because "a || main"
# would switch "set -e" off inside main.
if [ -z "${VOID_LIB:-}" ]; then main </dev/null; fi
