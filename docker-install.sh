#!/usr/bin/env bash
set -e
[ "$(id -u)" -eq 0 ] || { echo "Run as root"; exit 1; }
apt-get update
apt-get install -y git curl
command -v docker >/dev/null || curl -fsSL https://get.docker.com | sh
DIR="$HOME/Xray-Panel"
if [ -d "$DIR/.git" ]; then
  git -C "$DIR" pull --ff-only
else
  git clone https://github.com/Void-Security-13/Xray-Panel.git "$DIR"
fi
cd "$DIR"
docker compose up -d --build
echo "Done. Open port 2053 and change admin/admin now."
