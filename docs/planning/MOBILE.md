# Soryvu Mobile — Rencana receiver native

**Direncanakan · target versi TBD** · [Backlog](BACKLOG.md) · [Desain desktop](../../DESIGN.md)

## Hasil yang ingin dicapai

Setelah host menyetujui koneksi, pengguna dapat mengunci layar HP dan meletakkannya sebagai speaker tambahan. Audio terus terdengar, volume bisa diatur, dan pengguna bisa menghentikan sesi tanpa membuka aplikasi. Fokus pertama adalah Android sebagai penerima. Windows tetap menjadi host dan receiver browser tetap tersedia.

Uji saat layar terkunci adalah penentu kelayakan. Proses yang masih berjalan atau notifikasi yang masih terlihat belum membuktikan bahwa suara terus keluar. HP dimatikan, aplikasi dihentikan paksa, dan pemutaran setelah reboot di luar cakupan.

## Alur pengguna

1. Tekan Tampilkan 60 dtk di host dan Cari host di HP. Cocokkan sidik jari sebelum bergabung. Sebagai alternatif masukkan IP atau URL host lengkap dengan #sidik-jari di jaringan tepercaya. Tampilkan kode sesi sampai host mengizinkan atau menolak.
2. Setelah disetujui, ikuti audio yang sedang berjalan. Tampilkan nama sumber, status, volume lokal dan trim tambahan. Nilai awal trim 0 ms.
3. Kunci layar atau beralih aplikasi. Kontrol media hanya memengaruhi HP tersebut. Jeda membisukan pemutaran lokal, lanjut mengikuti posisi host terkini, dan berhenti menutup sesi.
4. Jika jaringan kembali sebelum sesi kedaluwarsa, kosongkan antrean lama dan selaraskan ulang. Jika akses kedaluwarsa atau ditolak, tampilkan tindakan untuk bergabung kembali. Jangan meminta persetujuan berulang secara otomatis.

## Tahapan implementasi

| ID | Hasil | Syarat selesai | Bergantung pada |
| --- | --- | --- | --- |
| M01 | Build Android minimal | Temukan SDK, NDK, JDK dan adb. Cocokkan versi dengan MyGo yang dipakai. Buat entri mobile terpisah, usulan mobile/main.go dan mobile/mygo.json. Hasilkan APK debug arm64 dan pasang di HP uji. | HP Android, toolchain |
| M02 | Receiver LAN | Gunakan internal/lan untuk izin host, clock, decoder dan playback. Pisahkan tes yang memanggil Capture dan StartCapture ke berkas tes Windows. Uji IP salah, izin ditolak, satu WAV dan satu siaran biner dengan layar aktif. | M01 |
| M03 | Audio layar terkunci | Hubungkan sesi Go ke NowPlaying dan plugin backgroundaudio. Buktikan suara tetap keluar selama 30 menit terkunci, tanpa membuka UI ulang. Uji kontrol media dan penghentian bersih. | M02 |
| M04 | Pemulihan dan sinkronisasi | Uji gangguan jaringan, telepon, ganti keluaran audio, mode hemat daya dan penyelarasan ulang dengan host. Ukur selisih fisik sesuai tabel pengujian. | M03 |
| M05 | APK uji internal | Rapikan UI native, pesan kesalahan dan panduan. Uji instalasi bersih, kompatibilitas desktop dan browser, lalu kemas APK beserta checksum. | M04 |

## Keputusan teknis

- Pertahankan satu repositori dan modul Go. Gunakan MyGo Native v1.0.0-beta.19 sebagai baseline. Profil desktop saat ini menetapkan minSdk 26. Pastikan dukungan versi sebelum menetapkan minimum Android. Gunakan ID aplikasi mobile terpisah, nilai akhir TBD.
- Jalur audio dimiliki sesi receiver yang tetap hidup ketika tampilan tidak aktif. UI hanya mengirim perintah dan membaca status. Jangan menggantungkan pengambilan paket atau sinkronisasi pada timer jendela desktop. Cegah player ganda saat UI dibuat ulang.
- Plugin [backgroundaudio](https://github.com/egoist/mygo/tree/v1.0.0-beta.19/plugins/backgroundaudio) menyediakan MediaSession dan foreground service mediaPlayback. Mulai dari tindakan pengguna saat aplikasi terlihat. Verifikasi manifest hasil build, izin jaringan, status notifikasi, audio focus dan callback Play, Pause, Stop. Petakan aksi ke sesi lokal. Saat berhenti, batalkan koneksi, lepaskan player dan bersihkan NowPlaying.
- Receiver saat ini memiliki Volume, Delay dan Close. Tambahkan kontrol jeda lokal dan status terstruktur internal. Jangan menentukan status dari teks UI. Saat audio focus hilang, hentikan suara lokal. Lanjut hanya ketika diizinkan dan pengguna belum menekan berhenti.
- Pertahankan protokol dan persetujuan host yang ada. Uji WAV, Siarkan sistem dan Sinkron PC + HP. Pada mode sinkron, gunakan timestamp host yang sama dengan monitor PC. Jangan menambah buffer tetap baru di HP. Android perlu diuji dengan penyimpanan daya aktif sebelum mempertimbangkan penguncian CPU atau Wi-Fi.
- TLS 1.3 wajib.  Jangan menyimpan token, isi audio atau kode persetujuan di log. Uji kebijakan HTTPS Android dan izin LAN pada versi target. Jika terblokir, evaluasi pilihan keamanan sebelum membuka akses lebih luas. Tidak memerlukan mikrofon, login atau cloud untuk receiver dasar.

## Pengujian penerimaan

Angka berikut adalah usulan target eksperimen. Catat model HP, versi OS, rute audio, jenis jaringan, durasi, putus audio, penggunaan baterai dan hasil pengukuran. Simpan hasil tanpa data pribadi.

| Skenario | Bukti yang dicari |
| --- | --- |
| Layar terkunci | Putar sinyal uji 30 menit dengan HP tanpa charger. Pastikan keluaran terdengar hingga akhir tanpa jeda tak diminta, termasuk selama 10 siklus kunci dan buka. Ulangi dengan penghemat baterai. |
| Kontrol sistem | Jeda, lanjut dan berhenti dari layar terkunci. Speaker lain tetap bermain. Setelah berhenti, koneksi dan layanan selesai, notifikasi hilang, tidak ada pemutaran ulang spontan. |
| Gangguan | Putuskan jaringan 5 detik dan 20 detik secara terpisah. Pada batas sesi saat ini 12 detik, uji pemulihan singkat dan permintaan izin ulang setelah kedaluwarsa. Pastikan audio lama tidak diputar kembali. |
| Perubahan perangkat | Terima panggilan, putuskan headset Bluetooth dan buka kembali aplikasi. Periksa perilaku audio focus dan pastikan tidak ada dua player atau keluaran keras tak terduga. |
| Sinkronisasi fisik | Ikuti [panduan kalibrasi](../../README.id.md). Rekam 600 pulsa per kondisi layar aktif dan terkunci. Target awal p95 selisih absolut PC–HP maksimal 20 ms pada mode sinkron. Laporkan maksimum, drift dan pulsa hilang. Ukur waktu sumber ke keluaran secara terpisah. |
| Regresi | Jalankan go test ./..., go vet ./..., npm run verify dan npm run kit:check:strict. Uji ulang host Windows, penerima browser dan penolakan perangkat. |

## Distribusi dan batasan

Mulai dengan APK debug lokal. Jangan aktifkan Play Store, signing produksi atau deploy otomatis. Bila pengujian gagal, hentikan sesi mobile dan gunakan receiver browser untuk sesi layar aktif. Perbarui host dan receiver bersamaan untuk TLS.

Pencarian DNS, pemilihan kanal dan host WAV Android perlu diuji pada perangkat fisik. Keputusan berikutnya adalah memilih perangkat uji, memastikan toolchain Android, dan menetapkan ambang baterai dari pengukuran awal.
