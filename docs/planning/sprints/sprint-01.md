# Sprint 01 — Validasi fondasi

Tahap implementasi lokal selesai · [Backlog](../BACKLOG.md)

Tujuan sprint adalah membuktikan bahwa aplikasi desktop Go dapat dibangun memakai MyGo dan mengeluarkan suara lokal pada target yang dipilih.

- [x] S01 — Validasi Go 1.27.3 atau lebih baru untuk egoist/mygo v1.0.0-beta.19. Catat versi yang benar-benar dipakai. Build aplikasi minimal dari salinan bersih, jalankan, tutup, lalu ulangi. Catat perintah dan keluaran build.
- [ ] S02 — Sepakati perangkat uji, sumber, target sinkronisasi dan mode rilis. Setelah persetujuan, gabungkan Projectkit tanpa kehilangan dokumen atau prototipe. Periksa perubahan dan jalankan pemeriksaan kit.
- [x] S03 — Putar WAV uji, jeda, lanjut, atur volume dan hentikan. Coba berkas rusak dan keluaran audio yang tidak tersedia. Pastikan pengguna dapat mencoba lagi tanpa menutup aplikasi.

Bukti selesai meliputi catatan build yang dapat diulang, hasil pemeriksaan kit, dan hasil uji audio lokal. Jika MyGo tidak mendukung API audio yang dibutuhkan, dokumentasikan hambatan dan bahas opsi sebelum mengganti stack.

## Catatan validasi S01

Template native MyGo v1.0.0-beta.19 berhasil dibuat di direktori sementara dengan Go 1.27.5 windows/amd64. Perintah `go build -o check.exe .` menghasilkan 17.729.536 byte dan `go test .` lulus. Ukuran ini berlaku untuk contoh tanpa optimasi rilis. Aplikasi Soryvu kemudian lulus dua siklus buka dan tutup jendela native. Lihat [hasil](../../../STATUS.md) dan [perintah uji](../../TESTING.md).

S02 — Projectkit sudah digabung, Windows x64 dan WAV dipakai untuk validasi lokal. Rilis tetap nonaktif. Pasangan perangkat riil dan ambang 20 ms masih usulan.
