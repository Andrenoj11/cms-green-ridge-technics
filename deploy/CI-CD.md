# CI/CD: GitHub Actions ke VPS Hostinger

Workflow [`CI/CD`](../.github/workflows/ci.yml) punya tiga job:

| Job | Kapan jalan | Isi |
|---|---|---|
| `verify` | Setiap push ke `main`, pull request, jalankan manual, dan tiap Senin 02:40 UTC | gofmt, `go vet`, `go test`, govulncheck, `npm ci` + `npm audit` + build panel admin, shellcheck dan tes skrip deploy, `docker build`, lalu smoke test container (`/healthz`, `/`, `/api/public/content`, `grt-cms seed`, `grt-cms backup`, restart) |
| `publish` | Hanya push ke `main` atau jalankan manual di `main`, setelah `verify` lolos | Push image yang **sudah dites** (dioper sebagai artifact, tidak di-build ulang) ke `ghcr.io/andrenoj11/cms-green-ridge-technics:<commit>`, lalu mengeluarkan digest-nya |
| `deploy` | Setelah `publish`, hanya kalau variable `VPS_DEPLOY_ENABLED` bernilai `true` | Mengirim digest lewat SSH ke user `grt-cms-ci` di VPS |

Pull request dan pemeriksaan mingguan tidak pernah mem-publish atau men-deploy. Publish memakai `GITHUB_TOKEN`, jadi tidak perlu PAT. Image-nya **publik**, sehingga VPS bisa menariknya tanpa login. Image hanya berisi binary dan panel admin; jangan pernah memasukkan secret ke build arg.

## Apa yang terjadi di VPS saat deploy

Kunci SSH CI tidak bisa membuka shell. Kunci itu hanya bisa menjalankan `/usr/local/sbin/green-ridge-cms-deploy` (salinan root-owned dari [ci-deploy.sh](ci-deploy.sh)), yang menerima **satu** digest `sha256:…` dari stdin. Lalu skrip itu:

1. Mengunci deploy (`flock`) supaya tidak ada dua deploy bersamaan.
2. Memastikan container `cms` sedang berjalan dan `/data` memakai volume `green-ridge-cms_cms_data`.
3. Memberi tag `grt-cms:rollback-<id>` pada image yang sedang jalan.
4. Menarik `ghcr.io/andrenoj11/cms-green-ridge-technics@<digest>`. Kalau gagal, tidak ada yang berubah.
5. **Backup database** dengan `grt-cms backup` di container **lama**, lalu menyimpannya di `/var/lib/green-ridge-cms-deploy/backups/` (root, 600). Hanya 10 backup terbaru yang disimpan. Kalau backup gagal, deploy berhenti dan tidak ada yang berubah.
6. Menjalankan image baru dengan `docker compose up --wait`.
7. Memeriksa `https://187.124.139.202/healthz` lewat Caddy lokal (`curl --fail --connect-to …:127.0.0.1:443`). Ini menguji TLS dan routing Caddy, bukan hanya status container.
8. Kalau langkah 6 atau 7 gagal: kembali otomatis ke image lama, job tetap ditandai gagal, dan path backup ditampilkan di log.

Kenapa perlu backup: migrasi SQLite hanya bisa maju, dan setiap perintah `grt-cms` menjalankan migrasi saat membuka database. Kalau rilis baru menambah migrasi, image lama mungkin tidak bisa lagi memakai database yang sudah termigrasi. Rollback otomatis hanya mengganti image, **tidak** mengganti database. Kalau image lama gagal jalan karena itu, log menampilkan `ROLLBACK FAILED`. Pulihkan dengan [langkah 8](#8-restore-backup-database).

Nama file backup berbentuk `cms-<waktu UTC>-<id image>.db`. `<id image>` adalah image yang menulis database itu, dan juga image yang cocok untuk menjalankannya: `grt-cms:rollback-<id image>`.

## File di VPS

| Lokasi | Isi | Dipasang oleh |
|---|---|---|
| `/etc/green-ridge-cms-ci/compose.yaml` | Salinan [compose.ci.yaml](compose.ci.yaml) | `setup-ci.sh` |
| `/etc/green-ridge-cms-ci/cms.env` | Environment CMS (root, 600), disalin dari `/opt/green-ridge-cms/.env` | `setup-ci.sh` (sekali) |
| `/usr/local/sbin/green-ridge-cms-deploy` | Salinan [ci-deploy.sh](ci-deploy.sh) | `setup-ci.sh` |
| `/etc/sudoers.d/green-ridge-cms-ci` | Izin sudo untuk satu perintah itu saja, tanpa argumen | `setup-ci.sh` |
| `/var/lib/grt-cms-ci/.ssh/authorized_keys` | Kunci CI dengan `restrict,command=…` (root-owned) | `setup-ci.sh` |
| `/var/lib/green-ridge-cms-deploy/` | `current-image`, `previous-image`, `last-backup`, `backups/` | `ci-deploy.sh` |

> **Jangan tertukar:** `/etc/green-ridge-ci/cms.env` (tanpa `-cms`) milik **landing page** dan berisi `CMS_API_URL` serta `REVALIDATE_SECRET` untuk container `web`. `/etc/green-ridge-cms-ci/cms.env` milik **CMS**. Kalau `REVALIDATE_SECRET` diganti, ubah keduanya.

User `grt-cms-ci` terpisah dari `grt-ci` milik landing page. Masing-masing punya kunci sendiri dan hanya bisa men-deploy aplikasinya sendiri.

---

## Langkah setup (sekali saja)

Prasyarat: CMS sudah berjalan dari deploy manual di [DEPLOY-IP.md](DEPLOY-IP.md), dan `https://187.124.139.202` sudah bisa dibuka.

### 1. Push pertama dan visibilitas package GHCR

1. Push commit ini ke `main`.
2. Di GitHub, buka repo **cms-green-ridge-technics → Actions → CI/CD**. Job `verify` dan `publish` harus hijau. `deploy` dilewati (skipped) karena `VPS_DEPLOY_ENABLED` belum diisi. Itu normal.
3. Package GHCR baru selalu **privat**, walaupun repo-nya publik. Ubah jadi publik: buka profil GitHub → **Packages → cms-green-ridge-technics → Package settings → Danger Zone → Change visibility → Public**.
4. Cek dari Mac bahwa image bisa ditarik tanpa login (ganti `<digest>` dengan digest di ringkasan job `publish`):

   ```sh
   docker logout ghcr.io
   docker pull ghcr.io/andrenoj11/cms-green-ridge-technics@<digest>
   ```

Kalau `publish` gagal dengan `denied` karena package dengan nama itu sudah pernah ada, buka **Package settings → Manage Actions access**, tambahkan repo ini dengan peran **Write**, lalu jalankan ulang workflow.

### 2. Buat SSH key khusus CI di Mac

Buat kunci baru. Jangan pakai kunci admin pribadi, dan jangan pakai kunci CI landing page (`green_ridge_ci`):

```sh
ssh-keygen -t ed25519 -C grt-cms-github-actions -f ~/.ssh/grt_cms_ci
```

- Biarkan passphrase kosong (tekan Enter dua kali). Kunci ini hanya untuk GitHub Actions.
- Kalau diminta menimpa file yang sudah ada, jawab `n` lalu cek dulu file itu.
- Jangan pernah memasukkan kunci privat ke git atau chat.

Upload **hanya kunci publiknya** ke VPS:

```sh
scp -i ~/.ssh/green_ridge_vps ~/.ssh/grt_cms_ci.pub deploy@187.124.139.202:/home/deploy/grt_cms_ci.pub
```

### 3. Jalankan setup di VPS

Di sesi SSH sebagai `deploy`:

```sh
cd /opt/green-ridge-cms
git pull --ff-only
sudo bash deploy/setup-ci.sh /home/deploy/grt_cms_ci.pub
```

Baris terakhir harus `CMS CI access installed. No container was restarted.` Setup ini:

- gagal kalau user `grt-cms-ci` sudah ada, atau kalau kuncinya sama dengan kunci `grt-ci`;
- gagal kalau container CMS dari deploy manual tidak berjalan;
- menyalin `/opt/green-ridge-cms/.env` ke `/etc/green-ridge-cms-ci/cms.env` hanya kalau file itu belum ada;
- tidak me-restart container apa pun, dan tidak menambahkan `grt-cms-ci` ke grup `docker` atau `sudo`.

Perhatikan dua kemungkinan peringatan:

- **`cms.env still contains ADMIN_PASSWORD`**: hapus baris itu dengan `sudo nano /etc/green-ridge-cms-ci/cms.env`. Akun admin sudah tersimpan di database.
- **`sshd uses AllowUsers/AllowGroups`**: tambahkan `grt-cms-ci` ke baris `AllowUsers` di `/etc/ssh/sshd_config` (atau file di `/etc/ssh/sshd_config.d/`), lalu jalankan `sudo sshd -t && sudo systemctl reload ssh`. Jangan tutup sesi SSH admin sebelum langkah 4 berhasil.

### 4. Tes akses terbatas

Dari Mac, tanpa men-deploy apa pun:

```sh
printf 'invalid\n' | ssh -T -o IdentitiesOnly=yes -i ~/.ssh/grt_cms_ci grt-cms-ci@187.124.139.202; echo "exit=$?"
```

Hasil yang benar: `Invalid image digest.` dan `exit=1`. Shell atau permintaan password sudo **tidak boleh** muncul.

Kalau login ditolak (`Permission denied`), biarkan sesi admin tetap terbuka dan cek `sudo journalctl -u ssh --since '5 minutes ago'`.

### 5. Isi environment `prod`, variables, dan secrets di GitHub

Semua ini diisi di repo **cms-green-ridge-technics**. Repo landing page punya pengaturannya sendiri.

**Environment:** buka **Settings → Environments → New environment**, beri nama `prod`. Di **Deployment branches and tags**, pilih **Selected branches and tags** dan tambahkan `main`. Kalau mau menyetujui setiap deploy secara manual, centang **Required reviewers**. Ini opsional.

**Variables:** buka **Settings → Secrets and variables → Actions → Variables**, lalu tambahkan sebagai *repository variables*:

| Variable | Nilai |
|---|---|
| `VPS_HOST` | `187.124.139.202` |
| `VPS_PORT` | `22` |
| `VPS_DEPLOY_ENABLED` | Jangan diisi dulu. Diisi di langkah 6. |

**Secrets:** buka **Settings → Environments → prod → Environment secrets**, lalu tambahkan:

| Secret | Nilai |
|---|---|
| `VPS_SSH_KEY` | Seluruh isi `~/.ssh/grt_cms_ci` (kunci **privat**) |
| `VPS_KNOWN_HOSTS` | Baris host key VPS yang sudah diverifikasi |

Untuk `VPS_SSH_KEY`, salin kunci privat langsung ke clipboard, lalu tempel di kolom secret:

```sh
pbcopy < ~/.ssh/grt_cms_ci
```

Untuk `VPS_KNOWN_HOSTS`, verifikasi dulu fingerprint-nya:

1. Di sesi SSH admin yang sudah terpercaya (atau lewat konsol browser Hostinger), lihat fingerprint server:

   ```sh
   sudo ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub
   ```

2. Di Mac, ambil host key lalu tampilkan fingerprint-nya:

   ```sh
   ssh-keyscan -t ed25519 187.124.139.202 > /tmp/grt-cms-known-hosts
   ssh-keygen -lf /tmp/grt-cms-known-hosts
   ```

3. **Hanya kalau kedua fingerprint `SHA256:…` sama persis**, salin isinya:

   ```sh
   pbcopy < /tmp/grt-cms-known-hosts
   ```

Tempel ke `VPS_KNOWN_HOSTS`. Isinya harus baris lengkap `187.124.139.202 ssh-ed25519 AAAA…`, bukan hanya `SHA256:…`. Workflow memakai `StrictHostKeyChecking=yes` dan tidak pernah menjalankan `ssh-keyscan` sendiri. Karena server-nya sama, isinya juga sama dengan `VPS_KNOWN_HOSTS` di repo landing page.

### 6. Deploy pertama

1. Tambahkan repository variable `VPS_DEPLOY_ENABLED` = `true`.
2. Buka **Actions → CI/CD → Run workflow**, pilih branch `main`, lalu **Run workflow**.
3. Ketiga job harus hijau. Job `deploy` diakhiri pemeriksaan `https://187.124.139.202/healthz` dari internet.

Pada deploy pertama, container dari deploy manual diganti dengan container yang memakai `/etc/green-ridge-cms-ci/compose.yaml`. Volume data tetap sama. Panel admin bisa terputus beberapa detik.

Cek di VPS:

```sh
sudo docker ps --filter label=com.docker.compose.project=green-ridge-cms
sudo cat /var/lib/green-ridge-cms-deploy/current-image
sudo ls -l /var/lib/green-ridge-cms-deploy/backups/
curl -I https://187.124.139.202/healthz
```

- Status container harus `healthy`.
- `current-image` harus sama dengan digest di ringkasan job `publish`.
- Harus ada satu file `cms-….db`.
- `curl` harus mengembalikan `200`.

Lalu login ke https://187.124.139.202 dan pastikan konten dan gambar lama masih ada.

Setelah ini, setiap push ke `main` yang lolos `verify` otomatis ter-deploy.

---

## Operasional

### 7. Rollback manual

Untuk kembali ke image sebelum deploy terakhir, jalankan di VPS:

```sh
sudo bash -c 'APP_IMAGE="$(cat /var/lib/green-ridge-cms-deploy/previous-image)" docker compose --env-file /dev/null -p green-ridge-cms -f /etc/green-ridge-cms-ci/compose.yaml up -d --no-deps --wait --wait-timeout 180 cms && cp /var/lib/green-ridge-cms-deploy/previous-image /var/lib/green-ridge-cms-deploy/current-image'
curl --fail -sS --connect-to 187.124.139.202:443:127.0.0.1:443 https://187.124.139.202/healthz
```

Hal yang perlu diperhatikan:

- **Kalau rilis yang dibatalkan menambah file di `backend/internal/db/migrations/`**, rollback image saja tidak cukup. Pakai langkah 8, yang mengembalikan image **dan** database sekaligus.
- **Rollback tidak bertahan sampai push berikutnya.** Push berikutnya ke `main` akan men-deploy lagi. Revert dulu commit yang bermasalah, atau set `VPS_DEPLOY_ENABLED=false` untuk sementara.
- **Untuk mundur lebih dari satu versi**, lihat daftar image yang tersedia dengan `sudo docker image ls grt-cms`. Lalu pakai langkah 8 dengan backup yang cocok.

### 8. Restore backup database

Pakai langkah ini kalau:

- rollback otomatis melaporkan `ROLLBACK FAILED` karena image lama tidak bisa memakai database yang sudah termigrasi;
- rollback manual ke rilis sebelum suatu migrasi;
- konten rusak dan perlu dikembalikan ke kondisi sebelum deploy tertentu.

Akibatnya: semua perubahan konten setelah waktu backup **hilang**. Gambar yang di-upload setelah itu tetap ada di disk tapi tidak lagi tercatat di database. Gambar yang dihapus setelah itu akan tampil rusak. Untuk pemulihan penuh beserta gambar, pakai arsip dari `deploy/backup.sh`.

Jalankan di VPS sebagai root, satu per satu:

```sh
sudo -i
ls -1 /var/lib/green-ridge-cms-deploy/backups/
cat /var/lib/green-ridge-cms-deploy/last-backup      # backup dari deploy terakhir
```

Pilih backup-nya, lalu tentukan image yang dipakai:

```sh
backup=/var/lib/green-ridge-cms-deploy/backups/cms-YYYYMMDDTHHMMSSZ-<id>.db   # ganti dengan nama file
id=${backup##*-}; id=${id%.db}
image=grt-cms:rollback-$id            # image yang menulis backup ini (pilihan paling aman)
# Atau, untuk tetap memakai rilis terbaru (database lama akan dimigrasi ulang olehnya):
# image=$(cat /var/lib/green-ridge-cms-deploy/current-image)
docker image inspect "$image" --format 'OK {{.Id}}'
```

Hentikan CMS, simpan database yang sekarang untuk berjaga-jaga, lalu pasang backup:

```sh
cms() { APP_IMAGE="$image" docker compose --env-file /dev/null -p green-ridge-cms -f /etc/green-ridge-cms-ci/compose.yaml "$@"; }
data=$(docker volume inspect --format '{{.Mountpoint}}' green-ridge-cms_cms_data)
keep=/var/lib/green-ridge-cms-deploy/pre-restore/$(date -u +%Y%m%dT%H%M%SZ)

cms stop cms
mkdir -p "$keep"
for f in cms.db cms.db-wal cms.db-shm; do if [ -f "$data/$f" ]; then cp -a "$data/$f" "$keep/"; fi; done
rm -f "$data/cms.db-wal" "$data/cms.db-shm"
install -o 65532 -g 65532 -m 640 "$backup" "$data/cms.db"

cms up -d --no-deps --wait --wait-timeout 180 cms
printf '%s\n' "$image" > /var/lib/green-ridge-cms-deploy/current-image
curl --fail -sS --connect-to 187.124.139.202:443:127.0.0.1:443 https://187.124.139.202/healthz
exit
```

Panel admin mati sejak `cms stop` sampai `cms up` selesai. Login, lalu cek konten dan halaman **Media**. Database sebelum restore tersimpan di `/var/lib/green-ridge-cms-deploy/pre-restore/`. Hapus folder itu kalau sudah tidak diperlukan.

Seperti di langkah 7: sebelum push berikutnya, revert dulu rilis yang bermasalah atau set `VPS_DEPLOY_ENABLED=false`.

### Mengubah environment CMS

Setelah CI aktif, environment CMS dibaca dari `/etc/green-ridge-cms-ci/cms.env`, **bukan** dari `/opt/green-ridge-cms/.env`. Contohnya `REVALIDATE_URL`, `REVALIDATE_SECRET`, atau `CMS_PUBLIC_URL` saat pindah ke domain. Ubah filenya, lalu jalankan ulang container dengan image yang sedang dipakai:

```sh
sudo nano /etc/green-ridge-cms-ci/cms.env
sudo bash -c 'APP_IMAGE="$(cat /var/lib/green-ridge-cms-deploy/current-image)" docker compose --env-file /dev/null -p green-ridge-cms -f /etc/green-ridge-cms-ci/compose.yaml up -d --no-deps --wait --wait-timeout 180 cms'
```

### Lain-lain

- **Jangan jalankan `docker compose up` atau `docker compose up --build` di `/opt/green-ridge-cms` lagi.** Perintah itu mengganti image dari CI dengan build lokal dan memakai `.env` yang lama. Perintah `docker compose exec cms …` di sana (misalnya `user create`, `media-rebase`) dan `sudo sh deploy/backup.sh` tetap aman dipakai.
- **Menjeda deploy otomatis:** set `VPS_DEPLOY_ENABLED=false`. Verify dan publish tetap berjalan.
- **Perubahan `ci-deploy.sh` atau `compose.ci.yaml`** tidak terpasang otomatis, karena kunci CI tidak bisa mengubah izinnya sendiri. Setelah di-review, pasang ulang sebagai admin:

  ```sh
  cd /opt/green-ridge-cms
  git pull --ff-only
  sudo install -o root -g root -m 755 deploy/ci-deploy.sh /usr/local/sbin/green-ridge-cms-deploy
  sudo install -o root -g root -m 644 deploy/compose.ci.yaml /etc/green-ridge-cms-ci/compose.yaml
  ```

- **Backup deploy bukan pengganti backup rutin.** Backup deploy hanya berisi database, hanya ada di VPS, dan hanya 10 terakhir. Tetap jalankan `deploy/backup.sh` (database + gambar) dan unduh hasilnya ke luar VPS.
- **Image rollback menumpuk.** Satu image `grt-cms:rollback-<id>` ditambahkan per deploy. Saat membersihkan disk dengan `sudo docker image ls grt-cms`, jangan hapus image yang sedang dipakai, image di `previous-image`, atau image yang id-nya masih muncul di nama file backup.
- **Kegagalan dan pemulihan.** Error biasa, SIGTERM, dan SIGHUP setelah image diganti memicu rollback otomatis. Mati listrik, SIGKILL, Docker daemon berhenti, atau disk penuh tetap perlu dipulihkan manual dengan langkah 7 atau 8. Ini bukan deploy tanpa downtime: panel admin bisa terputus beberapa detik.
- **Pemeriksaan HTTPS dari GitHub** dilakukan setelah deploy. Kalau gagal, job ditandai gagal tapi tidak memicu rollback lagi, karena penyebabnya bisa jaringan di luar VPS.

## Verifikasi lokal

```sh
bash -n deploy/setup-ci.sh deploy/ci-deploy.sh
docker run --rm -v "$PWD:/mnt:ro" -w /mnt koalaman/shellcheck:stable deploy/*.sh
docker run --rm -e GRT_DEPLOY_TEST_CONTAINER=1 -v "$PWD:/workspace:ro" node:22-bookworm-slim node /workspace/tests/ci-deploy.test.mjs
```

[tests/ci-deploy.test.mjs](../tests/ci-deploy.test.mjs) menjalankan `ci-deploy.sh` yang asli di container sekali pakai dengan `docker` dan `curl` palsu, tanpa akses ke Docker socket host. Tes ini mencakup:

- input ditolak dan perintah dengan argumen;
- deploy berhasil, termasuk urutan pull → backup → ganti;
- hanya 10 backup yang disimpan;
- registry gagal dan backup gagal;
- container atau volume tidak sesuai;
- `cms.env` tidak ada;
- health atau TLS gagal yang memicu rollback, dan rollback yang gagal.

Jaringan, autentikasi, dan Caddy yang sesungguhnya baru teruji saat setup dan deploy pertama.
