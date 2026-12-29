# Green Ridge CMS

CMS untuk landing page **Green Ridge Technics** (`compro-green-ridge-technics`). Dengan CMS ini, teks dan gambar website dalam 4 bahasa (ID, EN, AR, ZH) bisa diedit tanpa mengubah kode. Gambar disimpan di Cloudflare R2, jadi tidak perlu lagi disimpan di repo atau di image Docker landing page.

```
 Editor ──► cms.<domain> ──► Caddy ──► [grt-cms : Go + admin React]  ──► SQLite (/data)
                                              │ upload gambar          └► Cloudflare R2 ──► media.<domain> (CDN)
                                              │ setelah publish:
                                              └─ POST web:3000/api/revalidate
 Pengunjung ──► www.<domain> ──► Caddy ──► [web : Next.js] ── GET cms:8080/api/public/content (cache, jaringan internal)
```

## Stack

| Bagian | Teknologi | Alasan |
|---|---|---|
| API | Go 1.26, `net/http` standar (routing Go 1.22+), `database/sql` | Satu binary statis (sekitar 14 MB) tanpa framework. Hemat RAM di VPS. |
| Database | SQLite (`modernc.org/sqlite`, tanpa CGO), mode WAL | Cukup untuk CMS company profile. Backup cukup satu file, tidak perlu server database. |
| Admin | React 19, Vite 8, Tailwind CSS 4, TanStack Router + Query, lucide-react | SPA ringan. Hasil build di-*embed* ke binary Go, jadi deploy cukup satu container. |
| Gambar | Cloudflare R2 (S3 API, `minio-go`) | Bandwidth keluar gratis dan otomatis lewat CDN Cloudflare. |
| Auth | Session cookie `HttpOnly` + `SameSite=Strict`, password Argon2id | Lebih aman dan sederhana daripada JWT untuk panel admin. |

Konten disimpan sebagai JSON per entri dan divalidasi oleh **satu skema** di [backend/internal/schema/schema.go](backend/internal/schema/schema.go). Form di panel admin juga dirender otomatis dari skema yang sama. Karena itu tidak dipakai ORM atau sqlc: query-nya sedikit dan generik.

## Fitur

- **Konten yang bisa diedit:** Info Perusahaan, Beranda (foto hero + FAQ), Tentang Kami, Layanan, Insights, Lowongan (tautan lamaran dan masa berlaku per posisi), Galeri, Peralatan, Sertifikat & Legalitas, serta Judul Halaman & SEO.
- **Empat bahasa:** ada tab ID / EN / AR (kanan-ke-kiri) / ZH. Teks Indonesia tampil sebagai acuan saat menerjemahkan, dan ada penanda jumlah teks yang belum diterjemahkan. Teks yang kosong di situs otomatis memakai versi Indonesia.
- **Development dan Production:** Simpan draft tidak mengubah situs mana pun. **Publish ke Development** hanya mengubah landing page development (Vercel). **Publish ke Production** mengubah situs utama dan development. Keduanya memvalidasi field wajib. Entri bisa ditarik dari salah satu situs atau keduanya.
- **Rilis ke Production:** daftar semua konten dan urutan yang berbeda antara kedua situs. Pilih yang sudah dicek, lalu rilis bersamaan. Mengubah urutan langsung berlaku di Development, dan baru berlaku di Production setelah dirilis.
- **Media:** upload dengan drag & drop. Gambar otomatis diperkecil (maks. 2400 px), dikompres, dan metadata EXIF/GPS-nya dihapus. Ada teks alt per bahasa. Gambar yang masih dipakai tidak bisa dihapus.
- **Sertifikat (PDF):** upload PDF, isi penerbit dan masa berlaku, lalu publish. Sertifikat yang kedaluwarsa otomatis hilang dari situs dan ditandai **Kedaluwarsa** di CMS. PDF milik entri draft tidak ikut di API publik.
- **Pengguna & peran:** **Admin** bisa mengelola semua konten, pengguna, dan log. **Editor** bisa mengedit dan mempublish konten serta media. Tersedia log aktivitas (siapa mengubah apa, kapan).
- **Keamanan:** Argon2id, rate limit login, proteksi CSRF (`http.CrossOriginProtection`), CSP ketat, upload hanya JPG/PNG/WebP/GIF dan PDF tanpa skrip (SVG ditolak), dan validasi semua input di server.

## Struktur

```
backend/
  cmd/grt-cms/          main: serve, seed, import, user create, backup, media-rebase, healthcheck
  internal/schema/      model konten + validasi + fallback bahasa  ← ubah di sini untuk menambah field
  internal/api/         handler HTTP (auth, entri, media, pengguna, publik)
  internal/store/       query SQLite
  internal/imaging/     resize, orientasi EXIF, re-encode
  internal/storage/     disk lokal / Cloudflare R2
  internal/seed/        import konten awal (content.json dari landing page)
  web/dist/             hasil build admin (di-embed)
admin/src/              panel admin React
scripts/                export-landing-content.ts (membuat ulang seed dari landing page)
```

## Menjalankan di lokal

Kebutuhan: Go 1.26+ dan Node 22+.

```sh
cd admin && npm ci && cd ..
make seed        # sekali saja: impor konten + gambar landing page ke backend/data
make dev-api     # terminal 1, API di :8080
make dev-admin   # terminal 2, buka http://localhost:5173
```

Login default di lokal: `admin@example.com` / `ganti-password-ini` (bisa diubah lewat `ADMIN_EMAIL=… ADMIN_PASSWORD=… make dev-api`).

Untuk melihat landing page memakai CMS lokal, jalankan di repo landing:

```sh
CMS_MEDIA_URL=http://localhost:8080/files npm run build
CMS_API_URL=http://localhost:8080 REVALIDATE_SECRET=<sama dengan CMS> npm start
```

Lalu jalankan CMS dengan `REVALIDATE_URL=http://localhost:3000/api/revalidate REVALIDATE_SECRET=<secret>`.

Test: `make test` (Go vet + test, typecheck admin). Di GitHub, workflow [CI/CD](.github/workflows/ci.yml) menjalankan pemeriksaan lengkap di setiap push dan pull request.

## Deploy ke VPS

CMS berjalan di VPS yang sama dengan landing page dan bergabung ke jaringan Docker `green-ridge_default` milik landing page.

> **Belum punya domain untuk CMS?** Ikuti [deploy/DEPLOY-IP.md](deploy/DEPLOY-IP.md). CMS bisa diakses lewat `https://<IP VPS>` dengan sertifikat Let's Encrypt, dan gambar disimpan di VPS tanpa perlu R2. Langkah di bawah ini untuk setup dengan domain dan R2.

> **Deploy otomatis (CI/CD):** setelah deploy manual pertama, GitHub Actions bisa men-test, mem-publish image ke GHCR, dan men-deploy setiap push ke `main` ke VPS, lengkap dengan backup database dan rollback otomatis. Langkah setup, rollback, dan restore ada di [deploy/CI-CD.md](deploy/CI-CD.md).

### 1. Cloudflare R2

1. Di dashboard Cloudflare, buka **R2**, lalu **Create bucket**, misalnya `grt-media`.
2. Di bucket, buka **Settings → Custom Domains** dan tambahkan `media.greenridgetechnics.com`. Domain ini menjadi URL publik gambar.
3. Buka **R2 → Manage API tokens → Create API token** dengan izin **Object Read & Write** yang hanya berlaku untuk bucket tersebut. Catat Account ID, Access Key ID, dan Secret Access Key.

### 2. DNS & Caddy

Buat record DNS `cms` yang mengarah ke VPS. Lalu tambahkan blok berikut ke `deploy/Caddyfile` di repo landing page dan reload Caddy:

```caddy
cms.{$SITE_DOMAIN} {
	encode zstd gzip
	request_body {
		max_size 20MB
	}
	reverse_proxy cms:8080
}
```

### 3. Jalankan CMS

```sh
git clone <repo-cms> /opt/green-ridge-cms && cd /opt/green-ridge-cms
cp .env.example .env && chmod 600 .env && nano .env    # isi R2, ADMIN_*, REVALIDATE_SECRET (openssl rand -hex 32)
docker compose up -d --build
# Impor konten landing page saat ini beserta gambarnya ke R2 (sekali saja):
docker compose run --rm -v /opt/green-ridge/public:/assets:ro cms seed -assets /assets
```

Login di `https://cms.greenridgetechnics.com`. Setelah itu, **hapus `ADMIN_PASSWORD` dari `.env`** (akun sudah tersimpan di database). Pengguna lain bisa ditambahkan lewat menu **Pengguna**.

### 4. Sambungkan landing page

- **Saat build** (GitHub Actions): tambahkan *repository variable* `CMS_MEDIA_URL=https://media.greenridgetechnics.com`. Workflow sudah meneruskannya sebagai `--build-arg`.
- **Saat runtime**: buat file `/etc/green-ridge-ci/cms.env` (permission 600) berisi:
  ```
  CMS_API_URL=http://cms:8080
  REVALIDATE_SECRET=<secret yang sama dengan CMS>
  ```
  Lalu pasang ulang `deploy/compose.ci.yaml` ke `/etc/green-ridge-ci/compose.yaml`, sesuai [deploy/CI-CD.md](../compro-green-ridge-technics/deploy/CI-CD.md) di repo landing.

Tanpa `CMS_API_URL`, landing page tetap memakai konten bawaan di `lib/content.ts`. Kalau CMS sedang mati, landing page tetap menampilkan konten terakhir yang berhasil diambil.

## Operasional

| Tugas | Perintah |
|---|---|
| Backup database dan gambar lokal (aman saat CMS berjalan) | `sudo sh deploy/backup.sh`, hasilnya di `backups/cms-<tanggal>.tar.gz` |
| Pindah alamat gambar (misalnya dari IP ke domain) | `docker compose exec cms grt-cms media-rebase -from https://LAMA/files -to https://BARU/files`, lalu `docker compose restart cms` |
| Impor konten yang sudah disiapkan | Lihat [deploy/IMPORT.md](deploy/IMPORT.md) |
| Tambah user lewat CLI | `docker compose exec -e CMS_NEW_PASSWORD='…' cms grt-cms user create -email nama@gr-tech.id -name "Nama" -role editor` |
| Lihat log | `docker compose logs -f cms` |
| Status sinkron ke website | Dashboard → kartu **Sinkron ke website** |

Gambar di R2 tidak perlu di-backup terpisah karena R2 sudah redundan. Kalau memakai `STORAGE_DRIVER=local`, folder `/data/media` ikut di dalam volume `cms_data`.

## Menambah atau mengubah field

1. Ubah definisi di [backend/internal/schema/schema.go](backend/internal/schema/schema.go). Form admin dan validasi server langsung ikut berubah.
2. Tampilkan field baru di landing page lewat `lib/cms.ts` (tipe `SiteContent` dan `fromBundle`) dan komponen terkait.
3. Field lama yang dihapus dari skema otomatis hilang dari data saat entri disimpan berikutnya.

## API publik

`GET /api/public/content` mengembalikan semua konten yang sudah dipublish dalam satu JSON (`singletons`, `collections`, `media` beserta alt-nya). Respons ini mendukung ETag dan `Cache-Control: max-age=60`. Draft dan konten yang baru ada di Development tidak pernah ikut di respons ini, tetapi alamat gambar yang diunggah tetap tercantum di `media`.

`GET /api/development/content` mengembalikan format yang sama untuk landing page development. Wajib memakai header `Authorization: Bearer <DEVELOPMENT_TOKEN>`. Tanpa `DEVELOPMENT_TOKEN` di CMS, endpoint ini mati.
