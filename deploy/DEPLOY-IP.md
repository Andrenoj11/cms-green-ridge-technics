# Deploy CMS ke VPS dengan IP publik

Panduan ini menjalankan CMS di VPS yang sama dengan landing page, tanpa domain. Hasil akhirnya:

- Panel admin tersedia di **https://187.124.139.202**.
- Sertifikat HTTPS berasal dari Let's Encrypt, jadi browser tidak menampilkan peringatan.
- Gambar disimpan di volume Docker dan bisa diakses di `https://187.124.139.202/files/...`.

## Cara kerjanya

- Port 80 dan 443 di VPS sudah dipakai oleh Caddy milik landing page. Karena itu CMS **tidak membuka port sendiri**. Sebagai gantinya, satu blok tambahan di Caddyfile landing page meneruskan semua permintaan ke alamat IP itu ke container `cms`.
- Let's Encrypt hanya menerbitkan sertifikat untuk alamat IP yang berlaku 6 hari (profil `shortlived`). Caddy memperpanjangnya otomatis. Fitur ini butuh Caddy versi 2.10 atau lebih baru, dan opsi global `default_sni` (lihat langkah 4). Konfigurasinya sudah diuji dengan Caddy 2.11.7.
- Landing page belum membaca konten dari CMS. Langkah untuk menyambungkannya ada di bagian [Nanti: sambungkan landing page](#nanti-sambungkan-landing-page).

> **Deploy otomatis:** panduan ini adalah deploy pertama yang dilakukan manual. Setelah CMS berjalan, pasang CI/CD dengan mengikuti [CI-CD.md](CI-CD.md). Sesudah itu, setiap push ke `main` di-deploy otomatis oleh GitHub Actions, dan environment CMS dibaca dari `/etc/green-ridge-cms-ci/cms.env`, bukan lagi dari `.env` di bawah.

Semua perintah di bawah dijalankan sebagai user `deploy` di VPS, kecuali kalau disebut lain.

## 1. Ambil kode

**Kalau repo GitHub-nya publik:**

```sh
sudo install -d -o deploy -g deploy /opt/green-ridge-cms
git clone https://github.com/<akun>/cms-green-ridge-technics.git /opt/green-ridge-cms
```

**Kalau repo-nya privat**, pakai *deploy key* yang hanya bisa membaca:

```sh
ssh-keygen -t ed25519 -N "" -C grt-cms-vps -f ~/.ssh/grt_cms_deploy
cat ~/.ssh/grt_cms_deploy.pub
```

Salin isi kunci publik yang tampil ke GitHub: buka repo, lalu **Settings → Deploy keys → Add deploy key**. Biarkan **Allow write access** tidak dicentang. Setelah itu jalankan:

```sh
cat >> ~/.ssh/config <<'EOF'
Host github-grt-cms
  HostName github.com
  User git
  IdentityFile ~/.ssh/grt_cms_deploy
  IdentitiesOnly yes
EOF
sudo install -d -o deploy -g deploy /opt/green-ridge-cms
git clone git@github-grt-cms:<akun>/cms-green-ridge-technics.git /opt/green-ridge-cms
```

## 2. Isi konfigurasi

```sh
cd /opt/green-ridge-cms
cp deploy/env.ip.example .env
chmod 600 .env
nano .env
```

Isi `ADMIN_EMAIL` dan `ADMIN_PASSWORD`. Password minimal 10 karakter.

## 3. Build, isi konten awal, lalu jalankan

```sh
cd /opt/green-ridge-cms
sudo docker compose build
# Impor konten landing page saat ini beserta gambarnya. Cukup sekali.
sudo docker compose run --rm -v /opt/green-ridge/public:/assets:ro cms seed -assets /assets
sudo docker compose up -d --wait
sudo docker compose ps
```

- Build berlangsung beberapa menit (Node untuk panel admin, lalu Go) dan butuh RAM kosong sekitar 1,5 GB.
- Hasil seed yang benar: `Seeded and published 24 entries.`
- Kalau seed melaporkan ada gambar yang tidak ditemukan, perbarui dulu salinan landing page dengan `git -C /opt/green-ridge pull --ff-only`, lalu ulangi seed.

## 4. Tambahkan blok CMS ke Caddy landing page

Caddyfile landing page perlu dua tambahan:

- **Opsi global `default_sni 187.124.139.202` di paling atas file.** Browser tidak mengirim nama server (SNI) saat membuka alamat IP. Karena Caddy berjalan di dalam Docker, Caddy juga tidak tahu IP publik mana yang dituju. Tanpa opsi ini, sertifikat IP memang terbit, tapi koneksi gagal dengan `tlsv1 alert internal error`. Domain seperti `www.…` selalu mengirim SNI, jadi tidak terpengaruh.
- **Blok situs dari [Caddyfile.ip](Caddyfile.ip) di paling bawah.**

Semua perintah memakai path lengkap. Susun file baru dari cadangan, lalu validasi dengan image Caddy yang sedang dipakai (tanpa `docker compose pull`, supaya versinya tidak berubah):

```sh
cp /opt/green-ridge/deploy/Caddyfile ~/Caddyfile.sebelum-cms
{ printf '{\n\tdefault_sni 187.124.139.202\n}\n\n'; cat ~/Caddyfile.sebelum-cms; cat /opt/green-ridge-cms/deploy/Caddyfile.ip; } > ~/Caddyfile.baru
grep -c 187.124.139.202 ~/Caddyfile.baru      # harus 2
sudo docker run --rm -v "$HOME/Caddyfile.baru:/etc/caddy/Caddyfile:ro" \
  -e SITE_DOMAIN="$(grep '^SITE_DOMAIN=' /opt/green-ridge/.env | cut -d= -f2)" \
  caddy:2-alpine caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
```

Kalau ini file landing page pertama yang punya blok global, pastikan `~/Caddyfile.sebelum-cms` belum diawali `{`. Opsi global hanya boleh ada di satu blok paling atas.

Kalau hasilnya **`Valid configuration`**, pasang file baru lalu muat ulang Caddy:

```sh
cat ~/Caddyfile.baru > /opt/green-ridge/deploy/Caddyfile
sudo docker exec green-ridge-caddy-1 grep -c 187.124.139.202 /etc/caddy/Caddyfile
```

- **Kalau hasilnya `2`**, Caddy sudah melihat file baru. Reload tanpa downtime:
  ```sh
  sudo docker exec green-ridge-caddy-1 caddy reload --config /etc/caddy/Caddyfile --adapter caddyfile
  ```
- **Kalau hasilnya `0`**, Caddyfile dipasang ke container sebagai satu file, dan container masih memegang versi lama dari sebelum file itu diganti (misalnya oleh `git pull`). Buat ulang container Caddy. Landing page bisa terputus 1–2 detik:
  ```sh
  cd /opt/green-ridge && sudo docker compose up -d --force-recreate --no-deps caddy
  ```

Lalu cek:

```sh
sleep 30
sudo docker logs --since 3m green-ridge-caddy-1 2>&1 | grep -iE 'certificate obtained|"level":"error"'
curl -sS -o /dev/null -w 'CMS: %{http_code}\n' https://187.124.139.202/healthz
curl -sS -o /dev/null -w 'Landing: %{http_code}\n' https://www.greenridgetechnics.com/id
```

Hasil yang benar: `certificate obtained successfully` untuk `187.124.139.202`, `CMS: 200`, dan `Landing: 200`.

**Kalau ada masalah**, kembalikan Caddyfile lama dengan cara yang sama (reload, atau recreate kalau perlu):

```sh
cat ~/Caddyfile.sebelum-cms > /opt/green-ridge/deploy/Caddyfile
sudo docker exec green-ridge-caddy-1 caddy reload --config /etc/caddy/Caddyfile --adapter caddyfile
```

> Perubahan ini baru ada di VPS, belum di repo landing page. Masukkan blok global dan blok CMS yang sama ke `deploy/Caddyfile` saat perubahan landing page di-commit. Kalau tidak, `git pull` di `/opt/green-ridge` bisa menolak karena ada perubahan lokal, atau malah menghapus konfigurasi CMS.

## 5. Login pertama

1. Buka **https://187.124.139.202** dan login dengan akun dari langkah 2.
2. Buka **Akun**, lalu ganti password kalau perlu.
3. Hapus baris `ADMIN_PASSWORD` dari `.env`. Akunnya sudah tersimpan di database. Lalu jalankan ulang container:
   ```sh
   cd /opt/green-ridge-cms && nano .env && sudo docker compose up -d
   ```
4. Tambahkan editor lewat menu **Pengguna**.

## Operasional

| Tugas | Perintah (di `/opt/green-ridge-cms`) |
|---|---|
| Update ke versi terbaru | Otomatis lewat GitHub Actions setelah [CI/CD](CI-CD.md) dipasang. Sebelum itu: `git pull --ff-only && sudo docker compose up -d --build --wait` |
| Rollback atau restore database (setelah CI/CD) | Lihat [CI-CD.md](CI-CD.md#7-rollback-manual) |
| Backup database dan gambar | `sudo sh deploy/backup.sh`, hasilnya di `backups/cms-<tanggal>.tar.gz` |
| Unduh backup ke Mac (jalankan di Mac) | `scp -i ~/.ssh/green_ridge_vps 'deploy@187.124.139.202:/opt/green-ridge-cms/backups/cms-*.tar.gz' .` |
| Lihat log | `sudo docker compose logs -f cms` |
| Tambah user lewat CLI | `sudo docker compose exec -e CMS_NEW_PASSWORD='…' cms grt-cms user create -email nama@gr-tech.id -name "Nama" -role editor` |

- **Gambar hanya ada di VPS**, di dalam volume `green-ridge-cms_cms_data`. Simpan backup secara rutin di luar VPS.
- **Jangan jalankan `docker compose down -v`**, karena perintah itu menghapus database dan semua gambar.
- **Setelah CI/CD aktif**, jangan jalankan `docker compose up` di `/opt/green-ridge-cms`, karena perintah itu mengganti image dari CI dengan build lokal. Setiap langkah di bawah yang menyuruh mengubah `.env` lalu menjalankan `sudo docker compose up -d` dilakukan dengan cara di [CI-CD.md → Mengubah environment CMS](CI-CD.md#mengubah-environment-cms).

## Nanti: pindah ke domain `cms.greenridgetechnics.com`

1. Buat record DNS `A` untuk `cms` yang mengarah ke `187.124.139.202`.
2. Di `/opt/green-ridge/deploy/Caddyfile`, ganti baris `187.124.139.202 {` menjadi `cms.{$SITE_DOMAIN} {`. Blok `tls { … }` di bawahnya dan blok global `default_sni` di paling atas boleh dihapus. Lalu muat ulang Caddy seperti di langkah 4.
3. Ubah `CMS_PUBLIC_URL=https://cms.greenridgetechnics.com` di `.env`.
4. Perbarui URL gambar yang sudah tersimpan:
   ```sh
   sudo docker compose exec cms grt-cms media-rebase \
     -from https://187.124.139.202/files -to https://cms.greenridgetechnics.com/files
   sudo docker compose up -d
   ```

## Nanti: sambungkan landing page

Ikuti bagian **4. Sambungkan landing page** di [README](../README.md#4-sambungkan-landing-page). Selama CMS masih memakai IP, gunakan nilai berikut:

- **`CMS_MEDIA_URL`** (variabel build di GitHub Actions): `https://187.124.139.202/files`
- **`/etc/green-ridge-ci/cms.env`**: `CMS_API_URL=http://cms:8080` dan `REVALIDATE_SECRET` yang sama dengan di CMS.
- **`.env` CMS**: isi `REVALIDATE_URL=http://web:3000/api/revalidate` dan `REVALIDATE_SECRET`, lalu jalankan `sudo docker compose up -d`.
