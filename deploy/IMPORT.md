# Impor konten Company Profile 2026

`grt-cms import` menambahkan konten yang sudah disiapkan ke CMS yang sedang berjalan. Berbeda dengan `seed`, perintah ini aman untuk database yang sudah berisi.

Isi folder `import/company-profile-2026/` (hanya ada di Mac, tidak ikut ke Git karena memuat dokumen perusahaan dan karyawan):

- 17 sertifikat: 5 dokumen perusahaan langsung tayang, 12 sertifikat personel masuk sebagai **draft**
- 17 instrumen dan 10 foto galeri
- pembaruan Tentang Kami, foto layanan, dan teks halaman
- 4 foto stok lama di Galeri diturunkan menjadi draft (tidak dihapus)

## Urutan rilis

1. Deploy CMS versi baru, lalu landing page versi baru. Sebelum impor, landing page menampilkan konten bawaan untuk Peralatan dan Mutu & Kompetensi.
2. Salin folder dari Mac:

   ```sh
   scp -i ~/.ssh/green_ridge_vps -r import/company-profile-2026 deploy@187.124.139.202:~/
   ```

3. Di VPS, backup dulu:

   ```sh
   cd /opt/green-ridge-cms && sudo sh deploy/backup.sh
   ```

4. Siapkan perintahnya, lalu lakukan uji coba. `-dry-run` hanya memeriksa dan menampilkan rencana:

   ```sh
   chmod -R a+rX ~/company-profile-2026
   cms_import() {
     sudo env APP_IMAGE="$(sudo docker inspect -f '{{.Image}}' green-ridge-cms-cms-1)" \
       docker compose --env-file /dev/null -p green-ridge-cms -f /etc/green-ridge-cms-ci/compose.yaml \
       run --rm --no-deps -v "$HOME/company-profile-2026:/import:ro" cms import -dir /import "$@"
   }
   cms_import -dry-run
   ```

   Kalau CI/CD belum dipasang, pakai `sudo docker compose run --rm --no-deps -v "$HOME/company-profile-2026:/import:ro" cms import -dir /import -dry-run` di `/opt/green-ridge-cms`.

5. Kalau rencananya sudah sesuai, jalankan `cms_import`. Situs diperbarui dalam beberapa detik.
6. Hapus salinannya dari VPS: `rm -r ~/company-profile-2026`.

## Perilaku

- Dengan `-development`, impor hanya mengubah landing page development. Production tetap sama sampai kontennya dirilis lewat menu **Rilis ke Production**.
- Semua isian dan file diperiksa lebih dulu. Kalau ada yang salah, tidak ada yang diubah.
- Entri dengan slug atau judul yang sama dilewati.
- Kalau sebuah entri punya perubahan yang belum dipublish, pembaruan ikut masuk ke draft itu dan tidak langsung tayang.
- Impor yang sama tidak bisa dijalankan dua kali. `-force` mengulangnya dan **menimpa** isian yang sudah diedit.

## Setelah impor

- Buka **Sertifikat & Legalitas**, lalu publish sertifikat personel setelah pemiliknya setuju.
- Ganti foto Retrotec dan instrumen dengan foto milik sendiri.
