# Status — Soryvu

31 Desember 2026 · Build lokal Windows x64

## Rencana

**Selesai - dokumentasi lokal v0.4.0** - Seluruh 15 file docs/ tetap di PC dan diabaikan Git. Riwayat dan tag lama tetap utuh.

**Selesai - rilis publik v0.4.0** - Build distribusi lokal Windows x64 dan Android ARM64. Workflow Actions dibatalkan. Kunci updater publik diganti sebelum rilis pertama dan secret disinkronkan. Build uji lama memerlukan pemasangan manual.

**Berjalan - updater v0.4.0** - Implementasi dan build lokal selesai. Uji pembaruan nyata memerlukan rilis lebih tinggi, keystore distribusi Android dan HP fisik. Kunci Ed25519 pembaruan sudah disiapkan di GitHub Actions. Distribusi mengikuti proses lokal di atas.

**Berjalan - v0.3.0** - Build lokal dan tombol Cek update tersedia. Distribusi pertama tersedia di v0.4.0. Panduan (lokal `docs/VERSIONING.md`).

**Berjalan - discovery manual v0.2.0** - Implementasi dan tes PC selesai. Uji berikutnya pada HP fisik dengan Tampilkan 60 dtk dan Cari host.

**Berjalan - v0.2.0** - Uji host WAV Android, DNS lokal, USB via ADB dan Bluetooth PAN. Bluetooth RFCOMM dan USB tanpa ADB atau jaringan belum diimplementasikan.

**Berjalan · Android v0.2.0** — M01–M05 (lokal `docs/planning/MOBILE.md`). Receiver dan kontrol media tersedia dalam APK debug ARM64 di build/discovery-mobile/android. SDK, NDK, JDK dan adb tersedia.

Validasi lintas perangkat, terutama sinkronisasi fisik dan latensi perangkat Bluetooth.

## Progres

**Selesai · Audit v0.2.0** — Laporan dan bukti reproduksi (lokal `docs/planning/AUDIT.md`). Pengguna melaporkan berhasil mencoba aplikasi Android. Durasi dan skenario spesifik belum tercatat.

**Berjalan · v0.2.0** — Validasi fisik PC dan HP masih terbuka.

Implementasi S01–S10 mencakup pemutar, persetujuan host, receiver desktop dan browser, jeda, pengaturan volume dan waktu, audio sistem, satu keluaran WAV tambahan serta alat ukur. Lihat cakupan per tahap (lokal `docs/planning/BACKLOG.md`) dan [panduan](README.md).

**Selesai - regresi pascaaudit v0.2.0** - Monitor tetap aktif saat HP keluar, trim live dibatasi, stream macet dideteksi, status media mengikuti host. Windows dan Android memakai TLS 1.3 dengan sidik jari wajib. Build lokal perlu dipasang berpasangan.

## Verifikasi

- Dokumentasi lokal - npm run verify (32 tes ProjectKit, tes Go dan vet) dan npm run kit:check:strict lulus di workspace serta ekspor indeks tanpa docs/. Tes inisialisasi kini menyediakan dokumen contoh sendiri.

- [v0.4.0 publik](https://github.com/Kyuzan0/Soryvu/releases/tag/v0.4.0) - commit c4d15ac. Build lokal distribusi, sertifikat Android, versi 400, kedua tanda tangan Ed25519, SHA-256 kelima aset, endpoint latest dan unduhan anonim HTTP 206 lulus. npm run verify dan kit:check:strict lulus. Actions dibatalkan sebelum build distribusi lokal. Instalasi HP dan update ke versi berikutnya belum diuji.

- v0.4.0 - npm run verify (32 tes kit, go test dan go vet), kit:check:strict, go test -race untuk updater, desktop dengan dua sesi dan mobile, serta uji jendela Windows lulus. Uji lintas Node dan Go dengan kunci sekali pakai lulus, termasuk penolakan modifikasi. npm run build:local, apksigner dan aapt2 lulus, APK debug ARM64 kode 400 dengan izin installer. ADB kosong dan belum ada GitHub Release. Belum diuji instalasi aktual atau workflow signing produksi.

- v0.3.0 - npm run verify, go test ./..., go vet ./... dan npm run kit:check:strict lulus setelah koreksi inisialisasi manifest tambahan. Peninjauan indeks Git tidak menemukan artefak build, file signing, data audio atau environment lokal.

- v0.3.0 - npm run build:local berhasil. APK ARM64 debug lolos apksigner dan aapt2 dengan versionCode 300. Tes respons GitHub memakai simulasi. Pengujian pembaruan nyata menunggu rilis publik. Workflow draft belum dijalankan.

- Discovery manual lulus go test -race terpilih pada adaptor virtual, mencakup broadcast, sembunyikan, batas waktu, data tidak valid, hasil terlambat dan pin salah. TestLANPair, npm run verify dan npm run kit:check:strict lulus. ADB kosong.

- npm run verify (termasuk go test ./... dan go vet ./...), npm run kit:check:strict dan node --check server.js lulus. Pemindai melewati cache biner Gradle di atas 512 KB. Prototipe Node belum diuji dengan sertifikat lokal.
- go test -race -count=1 -p 1 -timeout 70s ./... lulus termasuk Edge, dua sesi PC, loopback dan VB-CABLE di satu mesin. Tes aliran macet, monitor, pin salah, kanal, trim dan status media lulus.
- go tool mygo build -o build/discovery dan build Android debug arm64 ke build/discovery-mobile lulus. apksigner verify lulus. APK SHA-256 FCBF44D1EBD4BE5A53540A7841C58B66DEA0BCED3214D02BEFB490E59AC67835.

## Kendala


**Terhambat · Android v0.2.0** — adb devices kosong. Instalasi bersih, kontrol layar terkunci, uji 30 menit, baterai dan pengukuran PC–HP memerlukan HP fisik.

Belum ada hasil pengukuran dua perangkat fisik. Instalasi, browser ponsel asli, kabel USB dan speaker Bluetooth fisik belum diuji. TLS wajib. Tidak ada publikasi atau perubahan firewall.

## Langkah berikutnya

Ukur keluaran dua perangkat nyata dan uji jaringan padat.

Koreksi waktu LAN otomatis aktif bawaan di desktop dan browser. Kalibrasi akustik masih memerlukan dua keluaran fisik.

## Build lokal 0.4.0

Gunakan build/local/v0.4.0/assets. Build lama belum mendukung TLS. Mode cepat memakai aliran 10 ms, sedangkan mode sinkron memakai CABLE Input dan jam bersama. Hasil pengujian lokal mencakup sinyal VB-CABLE sintetis, monitor PC tanpa suara dan dua konteks Edge. Belum tersedia pengukuran akustik PC dan HP fisik.
