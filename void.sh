#!/bin/sh
# Void Security 13 menu. It runs on the server itself, so every entry can act on
# Docker, the firewall and the kernel; panel settings go through the panel binary.
DIR="@DIR@"
RAW=https://raw.githubusercontent.com/Void-Security-13/Xray-Panel/v3.3.1-void

# Commands such as "void migrate" still go to the panel's own script.
if [ $# -gt 0 ]; then exec docker exec -it 3xui_app x-ui "$@"; fi

[ "$(id -u)" -eq 0 ] || { echo "Run as root"; exit 1; }
cd "$DIR" 2>/dev/null || { echo "Panel folder not found: $DIR"; exit 1; }
# The installer's helpers: questions, certificates, the panel binary.
VOID_LIB=1
. "$DIR/docker-install.sh"
set +e

yes_no() {
  ask "$1 [y/N]: " n
  case $ANSWER in [yY]*) return 0 ;; esac
  return 1
}

setting() { xui setting "$@"; }
value() { setting -show true 2>/dev/null | tr -d '\r' | sed -n "s/^$1: *//p" | head -n 1; }

restart_panel() { docker compose up -d --no-build && docker restart 3xui_app >/dev/null && echo "Panel restarted."; }

public_ip() { curl -4 -s -m 10 https://ifconfig.me || echo SERVER_IP; }

show_settings() {
  port=$(value port)
  base=$(value webBasePath)
  cert=$(xui setting -getCert true 2>/dev/null | tr -d '\r' | sed -n 's/^cert: *//p')
  scheme=http host=$(public_ip)
  if [ -n "$cert" ]; then
    scheme=https
    name=$(basename "$(dirname "$cert")")
    case $name in ip | custom | .) ;; *.*) host=$name ;; esac
  fi
  setting -show true
  echo "Panel address: $scheme://$host:$port$base"
}

reset_login() {
  ask "New username (empty = random): " "$(random 10)"
  user=$ANSWER
  ask "New password (empty = random): " "$(random 16)"
  pass=$ANSWER
  if yes_no "Turn off two-factor sign-in too?"; then
    setting -username "$user" -password "$pass" -resetTwoFactor=true >/dev/null || return 1
  else
    setting -username "$user" -password "$pass" >/dev/null || return 1
  fi
  echo "Username: $user"
  echo "Password: $pass"
  restart_panel
}

reset_path() {
  ask "New path (empty = random): " "$(random 16)"
  path=$(printf '%s' "$ANSWER" | tr -cd 'A-Za-z0-9_-')
  [ -n "$path" ] || return 1
  setting -webBasePath "/$path/" >/dev/null && restart_panel && show_settings
}

change_port() {
  ask "New panel port: " ""
  valid_port "$ANSWER" || { echo "Not a port number."; return 1; }
  if port_busy "$ANSWER"; then echo "Port $ANSWER is already in use."; return 1; fi
  setting -port "$ANSWER" >/dev/null && restart_panel && show_settings
}

reset_settings() {
  echo "Port, path, certificate and other panel settings go back to defaults. Users stay."
  yes_no "Continue?" || return 0
  setting -reset && restart_panel && show_settings
}

panel_status() {
  docker compose ps
  if docker exec 3xui_app sh -c 'ps | grep -q "[x]ray-linux"' 2>/dev/null; then echo "Xray: running"
  else echo "Xray: stopped"
  fi
}

restart_xray() {
  docker exec 3xui_app sh -c 'kill -USR1 $(pidof x-ui)' && echo "Xray restart requested."
}

autostart() {
  for name in 3xui_app 3xui_postgres void_postgres; do
    docker update --restart "$1" "$name" >/dev/null 2>&1
  done
  if [ "$1" = no ]; then echo "The panel will not start after a reboot."
  else
    if has systemctl; then systemctl enable docker >/dev/null 2>&1; fi
    echo "The panel starts with the server."
  fi
}

use_new_cert() {
  use_cert "/root/cert/$1/fullchain.pem" "/root/cert/$1/privkey.pem" && restart_panel && show_settings
}

ask_domain() {
  ask "Domain: " ""
  case $ANSWER in *[!A-Za-z0-9.-]* | "") echo "Not a domain."; return 1 ;; *.*) DOMAIN=$ANSWER ;; *) echo "Not a domain."; return 1 ;; esac
}

ssl_menu() {
  echo "1) Let's Encrypt for a domain"
  echo "2) Let's Encrypt for the server IP"
  echo "3) My own certificate files"
  echo "4) Remove SSL (plain HTTP)"
  echo "0) Back"
  ask "Choose: " 0
  case $ANSWER in
    1) ask_domain && { issue_cert "$DOMAIN" -d "$DOMAIN" && use_new_cert "$DOMAIN" || echo "Certificate failed."; } ;;
    2)
      ip=$(public_ip)
      issue_cert ip -d "$ip" --certificate-profile shortlived --days 6 && use_new_cert ip || echo "Certificate failed; is port 80 open?" ;;
    3)
      ask "Certificate file (fullchain) path: " ""
      crt=$ANSWER
      ask "Private key file path: " ""
      key=$ANSWER
      [ -f "$crt" ] && [ -f "$key" ] || { echo "File not found."; return 1; }
      mkdir -p cert/custom && cp "$crt" cert/custom/fullchain.pem && cp "$key" cert/custom/privkey.pem &&
        chmod 600 cert/custom/privkey.pem && use_new_cert custom ;;
    4) xui cert -reset && restart_panel && show_settings ;;
  esac
}

cloudflare_ssl() {
  ask_domain || return 1
  ask "Cloudflare API token (DNS edit): " ""
  [ -n "$ANSWER" ] || return 1
  CF_Token=$ANSWER
  export CF_Token
  has openssl || pkg openssl >/dev/null 2>&1
  acme="$HOME/.acme.sh/acme.sh"
  [ -x "$acme" ] || curl -fsSL https://get.acme.sh | sh >/dev/null 2>&1 || return 1
  "$acme" --issue --dns dns_cf -d "$DOMAIN" -d "*.$DOMAIN" --server letsencrypt --force || { echo "Certificate failed."; return 1; }
  mkdir -p "cert/$DOMAIN"
  "$acme" --installcert -d "$DOMAIN" --key-file "$DIR/cert/$DOMAIN/privkey.pem" \
    --fullchain-file "$DIR/cert/$DOMAIN/fullchain.pem" --reloadcmd "docker restart 3xui_app"
  [ -s "cert/$DOMAIN/privkey.pem" ] && use_new_cert "$DOMAIN"
}

ssh_tunnel() {
  echo "1) Panel reachable only through an SSH tunnel"
  echo "2) Panel reachable from anywhere"
  echo "0) Back"
  ask "Choose: " 0
  case $ANSWER in
    1)
      setting -listenIP 127.0.0.1 >/dev/null && restart_panel
      echo "On your computer: ssh -L 2222:127.0.0.1:$(value port) root@$(public_ip)"
      echo "Then open port 2222 on localhost with the same path as before." ;;
    2) setting -listenIP 0.0.0.0 >/dev/null && restart_panel ;;
  esac
}

firewall_menu() {
  has ufw || pkg ufw || { echo "Could not install ufw."; return 1; }
  echo "1) Status"
  echo "2) Open a port"
  echo "3) Close a port"
  echo "4) Turn the firewall on (SSH and panel ports stay open)"
  echo "5) Turn the firewall off"
  echo "0) Back"
  ask "Choose: " 0
  case $ANSWER in
    1) ufw status verbose ;;
    2) ask "Port: " ""; valid_port "$ANSWER" && ufw allow "$ANSWER" ;;
    3) ask "Port: " ""; valid_port "$ANSWER" && ufw delete allow "$ANSWER" ;;
    4)
      # Without the SSH port open, turning it on would lock the owner out.
      for p in $(sed -n 's/^Port  *\([0-9]*\).*/\1/p' /etc/ssh/sshd_config 2>/dev/null) 22 ${SSH_CONNECTION##* } $(value port); do
        ufw allow "$p/tcp"
      done
      ufw --force enable ;;
    5) ufw disable ;;
  esac
}

bbr_menu() {
  conf=/etc/sysctl.d/99-void-bbr.conf
  echo "Current: $(sysctl -n net.ipv4.tcp_congestion_control 2>/dev/null)"
  echo "1) Turn BBR on"
  echo "2) Turn BBR off"
  echo "0) Back"
  ask "Choose: " 0
  case $ANSWER in
    1)
      modprobe tcp_bbr 2>/dev/null
      printf 'net.core.default_qdisc=fq\nnet.ipv4.tcp_congestion_control=bbr\n' >"$conf"
      sysctl -p "$conf" || { rm -f "$conf"; echo "This kernel does not offer BBR."; } ;;
    2)
      rm -f "$conf"
      sysctl -w net.ipv4.tcp_congestion_control=cubic ;;
  esac
}

speed_test() {
  echo "Downloading 50 MB from Cloudflare..."
  speed=$(curl -s -o /dev/null -m 60 -w '%{speed_download}' "https://speed.cloudflare.com/__down?bytes=50000000") || echo "The test did not finish."
  echo "$speed" | awk '{ printf "Download: %.1f Mbit/s\n", $1 * 8 / 1000000 }'
}

backup() {
  out="$HOME/void-backup/$(date +%Y%m%d-%H%M%S)"
  (umask 077 && mkdir -p "$out") || return 1
  if grep -q '^COMPOSE_PROFILES=.*postgres' .env 2>/dev/null; then
    (umask 077 && docker compose exec -T postgres pg_dump -U xui xui >"$out/database.sql") || return 1
  elif [ -f db/x-ui.db ]; then
    # Stopped for the copy, so the file is complete.
    docker compose stop 3xui && (umask 077 && cp db/x-ui.db* "$out/"); ok=$?
    docker compose up -d --no-build
    [ "$ok" = 0 ] || return 1
  else
    echo "The database is on another server; back it up there."
    return 1
  fi
  echo "Saved to $out"
}

uninstall() {
  echo "This removes Void Security 13 from this server."
  yes_no "Continue?" || return 0
  wipe=no
  if yes_no "Also delete users, settings and certificates (cannot be undone)?"; then wipe=yes; fi
  if has systemctl; then
    systemctl disable --now void-update.path >/dev/null 2>&1
    rm -f /etc/systemd/system/void-update.path /etc/systemd/system/void-update.service
    systemctl daemon-reload >/dev/null 2>&1
  fi
  docker compose --profile postgres down
  docker rm -f 3xui_app void_postgres >/dev/null 2>&1
  docker rmi ghcr.io/void-security-13/xray-panel:1.0.0 >/dev/null 2>&1
  rm -f /usr/local/bin/void
  if [ "$wipe" = yes ]; then
    cd / && rm -rf "$DIR"
    echo "Removed, with all its data."
  else
    rm -f db/.self-update
    echo "Removed. Your data stays in $DIR; installing again brings it back."
  fi
  exit 0
}

menu() {
  cat <<'MENU'

========== Void Security 13 ==========
   0) Exit
--------------------------------------
   1) Update
   2) Uninstall
--------------------------------------
   3) Reset username and password
   4) Reset web base path
   5) Change port
   6) Reset settings
   7) View current settings
--------------------------------------
   8) Start
   9) Stop
  10) Restart
  11) Restart Xray
  12) Status
  13) Logs
--------------------------------------
  14) Enable autostart
  15) Disable autostart
--------------------------------------
  16) SSL certificate
  17) Cloudflare SSL certificate
  18) SSH tunnel access
  19) Firewall
--------------------------------------
  20) BBR
  21) Update geo files
  22) Speed test
  23) Back up the database
======================================
MENU
}

while tty; do
  menu
  ask "Choose [0-23]: " ""
  case $ANSWER in
    0) exit 0 ;;
    1) curl -fsSL "$RAW/docker-install.sh" | sh; exit $? ;;
    2) uninstall ;;
    3) reset_login ;;
    4) reset_path ;;
    5) change_port ;;
    6) reset_settings ;;
    7) show_settings ;;
    8) docker compose up -d --no-build ;;
    9) docker compose stop ;;
    10) restart_panel ;;
    11) restart_xray ;;
    12) panel_status ;;
    13) docker logs --tail 100 3xui_app ;;
    14) autostart unless-stopped ;;
    15) autostart no ;;
    16) ssl_menu ;;
    17) cloudflare_ssl ;;
    18) ssh_tunnel ;;
    19) firewall_menu ;;
    20) bbr_menu ;;
    21) docker exec -it 3xui_app x-ui update-all-geofiles ;;
    22) speed_test ;;
    23) backup ;;
    *) echo "Enter a number from 0 to 23." ;;
  esac
  ask "Press Enter for the menu..." ""
done
