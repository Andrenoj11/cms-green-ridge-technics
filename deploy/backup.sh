#!/bin/sh
# Backs up the CMS database and uploaded images to backups/cms-<date>.tar.gz.
# Safe while the CMS is running. Run from anywhere: sudo sh deploy/backup.sh
set -eu
cd "$(dirname "$0")/.."

stamp=$(date +%Y-%m-%d-%H%M)
db="backup-$stamp.db"
mkdir -p backups

docker compose exec -T cms grt-cms backup "/data/$db"
docker run --rm \
  -v green-ridge-cms_cms_data:/data \
  -v "$PWD/backups:/out" \
  alpine:3 sh -c "tar czf /out/cms-$stamp.tar.gz -C /data $db media; rc=\$?; rm -f /data/$db; exit \$rc"
chmod 600 "backups/cms-$stamp.tar.gz"
# Let the user who ran sudo download it with scp.
if [ -n "${SUDO_USER:-}" ]; then chown "$SUDO_USER" "backups/cms-$stamp.tar.gz"; fi
echo "Backup written to $PWD/backups/cms-$stamp.tar.gz"
