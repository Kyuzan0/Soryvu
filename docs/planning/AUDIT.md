# Audit implementasi Soryvu v0.2.0

31 Desember 2026 · [PRD](../../PRD.md) · [Backlog](BACKLOG.md) · [Mobile](MOBILE.md)

## Temuan prioritas

1. **Tinggi · P4, S07, S08.** Saat jumlah penerima menjadi nol, network.go baris 189 memanggil endLive. internal/lan/capture_windows.go menutup monitor lokal. Dalam mode Sinkron PC + HP, aplikasi sumber masih diarahkan ke kabel virtual sehingga PC bisa ikut senyap. Probe Go sementara dengan host live, monitor aktif dan nol peer membuktikan callback penghentian terpanggil dan monitor dilepas. Pisahkan penghentian transmisi dari kelangsungan monitor PC. Uji penerima terakhir keluar dan kedaluwarsa, lalu Stop eksplisit.
2. **Tinggi · P3, M04.** mobile/main.go baris 151 menerima trim sampai −350 ms. internal/lan/receiver.go baris 124–147 memajukan posisi baca melebihi data live yang tersedia. Probe sementara pada 48 kHz stereo memberi 12 blok dengan jadwal +40 hingga +150 ms. Pada 0 ms pemutar membaca 480 frame dan menyisakan 11 blok. Pada −350 ms pemutar membaca nol frame dan membuang 12 blok. Batasi koreksi berdasarkan cadangan waktu per mode dan tampilkan batas aktual pada UI. Tambahkan tes batas positif dan negatif.
3. **Sedang · M03.** mobile/main.go baris 114–125 menurunkan status media dari jeda lokal. Setelah sesi diumumkan, status Idle atau Reconnecting dari host dapat tetap tampil sebagai Playing. Temuan dari pembacaan kode. Uji urutan Receiving → Idle → Receiving dan kehilangan koneksi, termasuk status notifikasi dan hak melanjutkan audio.
4. **Sedang · M04.** internal/lan/receiver.go baris 254–320 menonaktifkan timeout aliran. Jika permintaan kontrol tetap berhasil saat blok audio berhenti tiba, receiver dapat menunggu terus. Uji jalur audio macet dengan kontrol tetap hidup dan bedakan dari sumber yang memang hening.
5. **Rendah · S02.** package.json dan mygo.json desktop mencantumkan 0.1.0 sedangkan build lokal memakai override 0.2.0 dan mobile/mygo.json memakai 0.2.0. npm run verify menjalankan pemeriksaan kit. CI memanggil tes Go secara terpisah. Samakan versi saat rilis dan masukkan pemeriksaan Go ke jalur verifikasi lokal sesuai AGENTS.md.

## Cakupan penerimaan

| Item | Bukti dan sisa pekerjaan |
| --- | --- |
| S01–S04, P1 | Build dan playback lokal, penolakan akses serta kedaluwarsa memiliki tes. Integrasi Windows dan persetujuan LAN lulus di PC. |
| S05, P2 | WAV dan live berfungsi dalam uji dua konteks Edge dan sesi desktop pada satu mesin. Pengguna melaporkan uji APK berhasil. Cakupan kontrol lintas perangkat fisik belum tercatat. |
| S06, P3 | Kalibrator sintetis tersedia. Belum ada hasil p95, maksimum, drift dan pulsa hilang dari 600 pulsa fisik untuk layar aktif dan terkunci. |
| S07–S08, P4 | Pemulihan singkat dan loopback diuji. P4 gagal pada kasus penerima terakhir. Pengujian jaringan padat dan gema fisik masih terbuka. |
| S09–S10, P5 | Browser diuji di Edge. Ada salinan WAV melalui WinMM dan jaringan IP via tethering. Bluetooth dan USB langsung antaraplikasi belum tersedia. Perlu matriks perangkat fisik untuk P2–P4. |
| M01–M02 | APK debug ARM64, checksum dan receiver tersedia. Uji pengguna positif. Model HP, versi Android dan cakupan tes belum dicatat. |
| M03–M04 | MediaSession, layanan foreground, kontrol, fokus dan sinkronisasi ada. Perlu uji 30 menit tanpa charger, 10 siklus layar, hemat daya, panggilan, lepas headset, gangguan 5 dan 20 detik serta konsumsi baterai. |
| M05 | Tanda tangan APK dan SHA-256 cocok. Instalasi bersih dan regresi pada HP perlu dicatat. |
| Lanjutan | Discovery otomatis, pemilihan kanal stereo dan host HP dijadwalkan untuk evaluasi setelah validasi layar terkunci. |

## Verifikasi

Tes bawaan lulus melalui go vet ./..., go test -race ./... dengan Edge, pemeriksaan integrasi Windows terpilih, npm run verify (32/32) dan npm run kit:check:strict. ADB tidak mendeteksi HP saat audit. Dua probe tambahan memakai overlay Go di direktori sementara. Kegagalannya belum menjadi tes permanen. Audit ini tidak mengubah perilaku aplikasi.
