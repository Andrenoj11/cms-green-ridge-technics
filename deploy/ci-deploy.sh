#!/bin/bash
# Root-owned forced command, installed at /usr/local/sbin/green-ridge-cms-deploy.
# Input is ONE sha256 digest on stdin, never shell code.
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
export HOME=/root
export COMPOSE_IGNORE_ORPHANS=true
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_CONFIG COMPOSE_FILE COMPOSE_PROJECT_NAME
umask 077

[[ $EUID -eq 0 && $# -eq 0 ]] || { echo 'Run the installed command as root without arguments.' >&2; exit 1; }
IFS= read -r -t 30 digest || { echo 'Expected an image digest on stdin.' >&2; exit 1; }
[[ "$digest" =~ ^sha256:[a-f0-9]{64}$ ]] || { echo 'Invalid image digest.' >&2; exit 1; }

readonly image="ghcr.io/andrenoj11/cms-green-ridge-technics@$digest"
readonly config_dir=/etc/green-ridge-cms-ci
readonly config="$config_dir/compose.yaml"
readonly state=/var/lib/green-ridge-cms-deploy
readonly backups="$state/backups"
readonly keep_backups=10
readonly volume=green-ridge-cms_cms_data
readonly public_host=187.124.139.202
cd "$config_dir"
install -d -o root -g root -m 700 "$state" "$backups"
exec 9>"$state/deploy.lock"
flock -w 300 9 || { echo 'Another deployment is still running.' >&2; exit 1; }

compose() {
  APP_IMAGE="$1" docker compose --env-file /dev/null -p green-ridge-cms -f "$config" "${@:2}"
}

[[ -f "$config_dir/cms.env" ]] || { echo "Missing $config_dir/cms.env. Run deploy/setup-ci.sh first." >&2; exit 1; }

# Resolve the current running container before changing anything.
container=$(docker ps -q --filter label=com.docker.compose.project=green-ridge-cms --filter label=com.docker.compose.service=cms)
[[ "$container" =~ ^[a-f0-9]+$ ]] || { echo 'Expected exactly one running cms container. Restore it manually first.' >&2; exit 1; }
data_volume=$(docker inspect --format '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Name}}{{end}}{{end}}' "$container")
[[ "$data_volume" == "$volume" ]] || { echo "The running cms container does not keep /data in $volume. Refusing to deploy." >&2; exit 1; }
previous_id=$(docker inspect --format '{{.Image}}' "$container")
[[ "$previous_id" =~ ^sha256:[a-f0-9]{64}$ ]] || exit 1
readonly previous="grt-cms:rollback-${previous_id#sha256:}"
docker image tag "$previous_id" "$previous"

# A registry/pull or configuration failure leaves the current application untouched.
docker pull "$image"
compose "$image" config --quiet

# Back up the database with the RUNNING (old) binary. Migrations only move forward
# and every grt-cms command migrates on open, so a backup made with the new image
# would already be migrated. The file name records the image that wrote it, which
# is also the rollback image to run with it: grt-cms:rollback-<id>.
volume_dir=$(docker volume inspect --format '{{.Mountpoint}}' "$volume")
[[ "$volume_dir" == /* && -d "$volume_dir" ]] || { echo "Cannot locate volume $volume on the host." >&2; exit 1; }
stamp=$(date -u +%Y%m%dT%H%M%SZ)
inside=".deploy-backup-$stamp.db"
readonly backup="$backups/cms-$stamp-${previous_id#sha256:}.db"
[[ ! -e "$backup" && ! -e "$volume_dir/$inside" ]] || { echo 'A backup with this timestamp already exists.' >&2; exit 1; }
if ! docker exec "$container" grt-cms backup "/data/$inside" >/dev/null; then
  rm -f -- "$volume_dir/$inside"
  echo 'Database backup failed; the running CMS was not changed.' >&2
  exit 1
fi
[[ -f "$volume_dir/$inside" && ! -L "$volume_dir/$inside" ]] || { echo 'Database backup was not written.' >&2; exit 1; }
mv -- "$volume_dir/$inside" "$backup"
[[ -f "$backup" && ! -L "$backup" ]] || { echo 'Database backup is not a regular file.' >&2; exit 1; }
chown root:root "$backup"
chmod 600 "$backup"
[[ "$(head -c 15 "$backup")" == 'SQLite format 3' ]] || { echo "Database backup $backup is not an SQLite file." >&2; exit 1; }
printf '%s\n' "$backup" > "$state/last-backup"
# Keep only the newest backups (names sort by UTC time).
mapfile -t expired < <(find "$backups" -maxdepth 1 -type f -name 'cms-*.db' -printf '%f\n' | sort -r | tail -n "+$((keep_backups + 1))")
for name in "${expired[@]}"; do
  rm -f -- "$backups/$name"
done
echo "Database backed up to $backup"

printf '%s\n' "$previous" > "$state/previous-image"
switched=false
rollback() {
  result=$?
  trap - EXIT HUP INT TERM
  if [[ "$switched" == true ]]; then
    echo 'Deployment failed; restoring the previous image.' >&2
    if compose "$previous" up -d --no-deps --wait --wait-timeout 180 cms; then
      printf '%s\n' "$previous" > "$state/current-image"
      echo 'Previous image restored.' >&2
    else
      echo 'ROLLBACK FAILED. Inspect the cms container from an administrator SSH session.' >&2
    fi
    echo "The database as it was before this deployment is in $backup" >&2
  fi
  exit "$result"
}
trap rollback EXIT
trap 'exit 130' INT
trap 'exit 143' HUP TERM
switched=true
compose "$image" up -d --no-deps --wait --wait-timeout 180 cms
# End-to-end check through the local Caddy (TLS + routing to cms:8080), not just
# the container status.
curl --fail --silent --show-error --retry 5 --retry-delay 3 --retry-all-errors \
  --connect-timeout 5 --max-time 15 \
  --connect-to "$public_host:443:127.0.0.1:443" \
  -o /dev/null "https://$public_host/healthz"
printf '%s\n' "$image" > "$state/current-image"
switched=false
trap - EXIT HUP INT TERM
printf 'Deployed %s\n' "$image"
