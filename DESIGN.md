# Design — Soryvu

[Produk](PRD.md)

## Android · Opsi C

Tab Siarkan, Speaker, Terima dan Setelan berbagi satu sesi. Pindah tab atau mengganti warna tidak menghentikan audio. Terima menjadi tab awal. Setelan menyimpan nama palet di `mobile-prefs.json` bersama volume, koreksi dan kanal. Tema bawaan Midnight Violet berlaku pula untuk preferensi lama atau nama yang tidak dikenal.

Kode QR dibuat lokal dari tautan host yang sama dengan tombol salin. Persetujuan koneksi tetap melalui host. Jeda siaran HP menghentikan pengiriman LAN dan membuang blok audio selama jeda. Izin proyeksi sistem tetap aktif sampai siaran dihentikan. Saat dilanjutkan, antrean baru memakai mode waktu yang sama. Animasi gelombang menunjukkan aktivitas sesi, bukan pengukuran amplitudo.

## Keputusan UI desktop

Soryvu memakai MyGo Native dengan paket Go `ui` bergaya **WinUI 3 Fluent Dark** (aksen `#53D9B0`, `VibrancyMica`, `TitleBarHidden`, `StateKey: "main"`, **Sidebar** 5 halaman: *Host LAN*, *Speaker*, *Speaker LAN*, *Pemutar*, *Pengaturan*, serta system tray dinamis). Tampilan memanggil layanan sesi melalui API Go. Pemrosesan audio dan jaringan berjalan terpisah dari pembaruan tampilan. Saat jendela diminimalkan, ticker visual dilewati sementara audio tetap berjalan.

Bandingkan RAM, CPU, waktu buka dan ukuran executable untuk build rilis saat diam, streaming dan diminimalkan. Catat perangkat serta versi build. Angka performa dari diskusi awal hanya perkiraan.

## Arsitektur sistem

Sumber → blok PCM bertanda waktu → antrean per speaker → buffer penerima → keluaran audio.

Host menjalankan jalur pemutaran lokal dengan jadwal yang sama. Satu proses Go per perangkat desktop. UI, API audio OS, dan jalur koneksi dipisahkan supaya keputusan MyGo tidak mengikat format audio. Tidak ada kebutuhan database, Docker, atau cloud untuk demonstrasi ini.

| Komponen | Tanggung jawab |
| --- | --- |
| `main.go`, `network.go`, `speakers_ui.go`, `calibrate_ui.go`, `confirm.go`, `theme.go`, `tray.go` | Shell WinUI 3 MyGo Native, token tema, 5 halaman (termasuk tab *Speaker* L/R & *Kalibrasi Otomatis*), modal konfirmasi, dan system tray dinamis |
| `mobile/` | Penerima, Host WAV dan siaran audio HP Android ARM64 (MyGo Native, `backgroundaudio`, `playbackcapture`) |
| `assets/` & `tools/assets/` | Ikon aplikasi, 34 ikon UI SVG, 4 ikon tray, banner, dan generator PNG |
| `internal/audio` | Validasi WAV, visualisasi peak, WASAPI, dan satu salinan WinMM (`sync.Once` stop) |
| `internal/calibrate` | Kalibrasi otomatis mikrofon tunggal (chirp FFT, jadwal berselang-seling, solver trim, profil & ekspor/impor JSON) |
| `internal/lan` | Host HTTPS, sesi TLS 1.3, waktu/warmup jam, loopback, masking per-peer & routing kanal L/R (`channel.go`), penerima Go, discovery UDP 4319, dan halaman browser |
| `internal/update` | Pemeriksa rilis GitHub (fallback redirect `releases/latest`), verifikasi Ed25519, `InfoBar`, dan modal in-app `ui.Dialog` |
| `cmd/calibrate` | Pembuatan dan analisis pulsa stereo |
| `tests/browser.py` | Uji penerima dengan dua konteks Edge |

## Transport dan waktu

HTTPS lokal di atas TCP memungkinkan browser menerima blok dari proses Go yang sama tanpa gateway tambahan. WAV PCM 16-bit dikirim per 80 ms dengan nomor urut, generasi sesi, format dan waktu pemutaran. Biaya data 48 kHz stereo sekitar 2,05 Mbps per speaker sesudah Base64, di luar header. UDP dan Opus masih opsi optimasi.

Penerima mengestimasi perbedaan jam dari waktu pulang-pergi permintaan singkat. Saat file mulai, host memberi waktu 800 ms untuk mengisi buffer. Penerima yang terlambat meminta posisi berjalan. Pergantian generasi membuang antrean lama. Penerima desktop membatasi pembacaan awal decoder MyGo. Browser memakai Web Audio. Koreksi manual -10 sampai +350 ms mengompensasi latensi perangkat berbeda. Penyelarasan fisik masih harus diukur.

Siaran sistem memakai WASAPI 48 kHz stereo. Berbeda dari WAV, jalur ini mengirim aliran HTTPS biner kontinu dengan blok 10 ms, 16 byte metadata dan 1.920 byte PCM. Saat memasuki mode `live`, penerima menjalankan warmup sinkronisasi jam 5 probe cepat (`25 ms`) lalu heartbeat setiap `500 ms` dengan pembulatan `math.Round(clock.offset)`. Host menyimpan maksimal 24 blok (slot lama dikosongkan) dan membuang antrean tertinggal. Pada jalur langsung (`Siarkan sistem`), penerima native dan browser memakai offset global tetap `+55 ms` di atas `DirectLead` tanpa buffer adaptif per perangkat. Mode sinkron memakai keluaran virtual VB-CABLE sebagai sumber terpisah dan menjadwalkan monitor lokal serta HP pada `160 ms`. Perubahan perangkat default ke kabel yang sama akan menghentikan sesi sinkron untuk mencegah umpan balik. Bila host mati (12 detik tanpa respons) atau dimulai ulang (sidik jari TLS berubah), penerima otomatis memutus sesi.

Salinan WAV lokal memakai empat buffer WinMM dan pengali volume terpisah. Pengujian tidak menjamin waktu identik pada perangkat Bluetooth.

## Keamanan dan privasi

Mode lokal tidak membuka port. Discovery bersifat manual. Host dapat mengumumkan penanda dan sidik jari publik melalui broadcast UDP 4319 selama 60 detik. HP hanya mendengarkan selama tiga detik saat diminta. Hasil perlu dicocokkan dengan layar host sebelum pairing TLS. Host mengikat satu IP privat pada TCP 4318. Kunjungan ke halaman tidak memberikan audio. Permintaan bergabung membuat kredensial acak dengan kode pembanding, terikat ke alamat peminta. Host harus menyetujui sebelum pengiriman. Maksimal 16 sesi termasuk permintaan tertunda. Sesi berakhir setelah 12 detik tanpa permintaan atau saat host diputuskan. TLS 1.3 wajib. Receiver native memeriksa 96 bit awal SHA-256 sertifikat sesi sebelum bergabung. Mode USB mengikat loopback melalui ADB. Batasi penggunaan ke LAN tepercaya.

## Projectkit

Profil `go` sudah digabung. Jalankan `npm run verify`, `npm run kit:docs`, `npm run kit:check`, dan `npm run kit:check:strict`. Build lokal Windows memakai `npm run build:local` (`scripts/build-soryvu.ps1`).

## Koreksi otomatis

Host WAV membandingkan posisi keluaran yang dilaporkan mixer dengan waktu sejak mulai. Receiver memilih pengukuran dengan perjalanan pulang-pergi terpendek dari 16 sampel terakhir dan memperbarui estimasi selisih jam. Sambungan ulang menghapus estimasi lama.

Desktop membandingkan posisi mixer dengan jumlah frame yang sudah didekode. Browser memakai getOutputTimestamp jika tersedia, dengan outputLatency dan baseLatency sebagai cadangan. Untuk simpangan kecil di atas 2 ms, kedua penerima memperbaiki tempo secara bertahap hingga 1%. Setelah diskontinuitas besar, jadwal ditambatkan ulang. Trim manual ditambahkan di atas koreksi otomatis.

Koreksi tidak mengukur rambatan akustik atau seluruh jeda internal speaker. Loopback tetap memiliki buffer siaran. Keluaran WinMM tambahan tidak menggunakan pengendali sinkronisasi LAN.
