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
  if docker compose pull 3xui; then docker compose up -d --no-build
  else docker compose up -d --build
  fi
  printf '#!/bin/sh\nexec docker exec -it 3xui_app x-ui "$@"\n' > /usr/local/bin/void && chmod +x /usr/local/bin/void
  echo "Done. Open port 2053. Type void to set your login."
}

main </dev/null
