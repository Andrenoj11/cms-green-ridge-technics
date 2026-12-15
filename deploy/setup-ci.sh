#!/bin/bash
# Run manually as an administrator: sudo bash deploy/setup-ci.sh /path/to/key.pub
# Installs restricted CI deployment access for the CMS. Restarts no container.
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
[[ $EUID -eq 0 && $# -eq 1 ]] || { echo 'Usage: sudo bash deploy/setup-ci.sh /path/to/key.pub' >&2; exit 1; }
source_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
readonly source_dir
readonly key_file="$1"
readonly user=grt-cms-ci
readonly config_dir=/etc/green-ridge-cms-ci
readonly manual_env=/opt/green-ridge-cms/.env
[[ -f "$key_file" ]] || { echo 'Public key file not found.' >&2; exit 1; }
ssh-keygen -lf "$key_file" >/dev/null
key=$(awk 'NF { print $1 " " $2 }' "$key_file")
[[ "$key" =~ ^ssh-ed25519\ [A-Za-z0-9+/=]+$ ]] || { echo 'Provide exactly one Ed25519 public key.' >&2; exit 1; }
if grep -qsF "${key#ssh-ed25519 }" /var/lib/grt-ci/.ssh/authorized_keys; then
  echo 'This key is already used by grt-ci (landing page). Create a separate key for the CMS.' >&2
  exit 1
fi

# Fail rather than silently changing an account that already exists.
if id "$user" >/dev/null 2>&1; then
  echo "$user already exists. This setup is one-time; review existing access before changing it." >&2
  exit 1
fi
command -v docker >/dev/null
command -v flock >/dev/null
command -v curl >/dev/null
command -v visudo >/dev/null
docker compose version >/dev/null

# The manual deployment (deploy/DEPLOY-IP.md) must already be running; CI only replaces its image.
container=$(docker ps -q --filter label=com.docker.compose.project=green-ridge-cms --filter label=com.docker.compose.service=cms)
[[ "$container" =~ ^[a-f0-9]+$ ]] || { echo 'The existing green-ridge-cms cms container must be running. Follow deploy/DEPLOY-IP.md first.' >&2; exit 1; }
data_volume=$(docker inspect --format '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Name}}{{end}}{{end}}' "$container")
[[ "$data_volume" == green-ridge-cms_cms_data ]] || { echo "The cms container keeps /data in '$data_volume', expected green-ridge-cms_cms_data." >&2; exit 1; }
docker network inspect green-ridge_default >/dev/null

install -d -o root -g root -m 755 "$config_dir"
if [[ -e "$config_dir/cms.env" ]]; then
  echo "Keeping existing $config_dir/cms.env."
else
  [[ -f "$manual_env" ]] || { echo "$manual_env not found; cannot create $config_dir/cms.env." >&2; exit 1; }
  install -o root -g root -m 600 "$manual_env" "$config_dir/cms.env"
  echo "Copied $manual_env to $config_dir/cms.env."
fi
chown root:root "$config_dir/cms.env"
chmod 600 "$config_dir/cms.env"
if grep -qE '^[[:space:]]*ADMIN_PASSWORD=[^[:space:]]' "$config_dir/cms.env"; then
  echo "WARNING: $config_dir/cms.env still contains ADMIN_PASSWORD. It is only needed for the first admin; remove that line." >&2
fi
install -o root -g root -m 644 "$source_dir/compose.ci.yaml" "$config_dir/compose.yaml"
install -o root -g root -m 755 "$source_dir/ci-deploy.sh" /usr/local/sbin/green-ridge-cms-deploy
APP_IMAGE=grt-cms:validation docker compose --env-file /dev/null -p green-ridge-cms -f "$config_dir/compose.yaml" config --quiet

useradd --system --user-group --home-dir /var/lib/$user --shell /bin/bash "$user"
# root ownership prevents the CI account from changing its forced command.
install -d -o root -g root -m 755 /var/lib/$user
install -d -o root -g root -m 755 /var/lib/$user/.ssh
printf 'restrict,command="/usr/bin/sudo -n /usr/local/sbin/green-ridge-cms-deploy" %s\n' "$key" > /var/lib/$user/.ssh/authorized_keys
chown root:root /var/lib/$user/.ssh/authorized_keys
chmod 644 /var/lib/$user/.ssh/authorized_keys
sudoers_tmp=$(mktemp)
trap 'rm -f "$sudoers_tmp"' EXIT
printf '%s ALL=(root) NOPASSWD: /usr/local/sbin/green-ridge-cms-deploy ""\n' "$user" > "$sudoers_tmp"
visudo -cf "$sudoers_tmp"
install -o root -g root -m 440 "$sudoers_tmp" /etc/sudoers.d/green-ridge-cms-ci

# sshd may only admit listed accounts; the new one must be among them.
sshd_access=$(sshd -T 2>/dev/null | grep -iE '^(allowusers|allowgroups) ' || true)
if [[ -n "$sshd_access" ]]; then
  echo "WARNING: sshd uses AllowUsers/AllowGroups. Make sure $user is allowed, or its login will be refused:" >&2
  printf '%s\n' "$sshd_access" >&2
fi
echo 'CMS CI access installed. No container was restarted.'
