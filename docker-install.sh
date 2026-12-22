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

main() {
  [ "$(id -u)" -eq 0 ] || { echo "Run as root"; exit 1; }
  has git && has curl || pkg git curl ca-certificates
  has docker && docker compose version >/dev/null 2>&1 || install_docker
  if has systemctl; then systemctl enable --now docker
  elif has rc-service; then rc-update add docker default; rc-service docker start; sleep 5
  fi
  DIR="$HOME/Xray-Panel"
  if [ -d "$DIR/.git" ]; then git -C "$DIR" pull --ff-only
  else git clone https://github.com/Void-Security-13/Xray-Panel.git "$DIR"
  fi
  cd "$DIR"
  ask_port
  docker compose pull 3xui || docker compose build 3xui
  if [ -n "$PORT" ]; then
    docker compose stop 3xui
    docker compose run --rm --no-deps --entrypoint /app/x-ui 3xui setting -port "$PORT"
  fi
  docker compose up -d --no-build
  printf '#!/bin/sh\nexec docker exec -it 3xui_app x-ui "$@"\n' > /usr/local/bin/void && chmod +x /usr/local/bin/void
  echo "Done. Panel port: ${PORT:-2053 unless you changed it before}. Type void to set your login."
}

main </dev/null
