# Design — Soryvu

[Produk](PRD.md) · [Backlog](docs/planning/BACKLOG.md)

## Keputusan UI desktop

Soryvu memakai MyGo Native dengan paket Go `ui`. Tampilan memanggil layanan sesi melalui API Go. Pemrosesan audio dan jaringan berjalan terpisah dari pembaruan tampilan. Saat jendela diminimalkan, hentikan pembaruan visual yang tidak diperlukan dan uji bahwa audio tetap berjalan.

Bandingkan RAM, CPU, waktu buka dan ukuran executable untuk build rilis saat diam, streaming dan diminimalkan. Catat perangkat serta versi build. Angka performa dari diskusi awal hanya perkiraan.

## Arsitektur sistem

Sumber → blok PCM bertanda waktu → antrean per speaker → buffer penerima → keluaran audio.

Host menjalankan jalur pemutaran lokal dengan jadwal yang sama. Satu proses Go per perangkat desktop. UI, API audio OS, dan jalur koneksi dipisahkan supaya keputusan MyGo tidak mengikat format audio. Tidak ada kebutuhan database, Docker, atau cloud untuk demonstrasi ini.

| Komponen | Tanggung jawab |
| --- | --- |
| main.go dan network.go | UI MyGo Native, pemilihan peran dan kontrol |
| internal/audio | WAV, visualisasi, WASAPI dan satu salinan WinMM |
| internal/lan | Host HTTPS, sesi, waktu, loopback, penerima Go dan halaman ponsel |
| cmd/calibrate | Pembuatan dan analisis pulsa stereo |
| tests/browser.py | Uji penerima dengan dua konteks Edge |

## Transport dan waktu

HTTPS lokal di atas TCP memungkinkan browser menerima blok dari proses Go yang sama tanpa gateway tambahan. WAV PCM 16-bit dikirim per 80 ms dengan nomor urut, generasi sesi, format dan waktu pemutaran. Biaya data 48 kHz stereo sekitar 2,05 Mbps per speaker sesudah Base64, di luar header. UDP dan Opus masih opsi optimasi.

Penerima mengestimasi perbedaan jam dari waktu pulang-pergi permintaan singkat. Saat file mulai, host memberi waktu 800 ms untuk mengisi buffer. Penerima yang terlambat meminta posisi berjalan. Pergantian generasi membuang antrean lama. Penerima desktop membatasi pembacaan awal decoder MyGo. Browser memakai Web Audio. Koreksi manual -10 sampai +350 ms mengompensasi latensi perangkat berbeda. Penyelarasan fisik masih harus diukur.

Siaran sistem memakai WASAPI 48 kHz stereo. Berbeda dari WAV, jalur ini mengirim aliran HTTPS biner kontinu dengan blok 10 ms, 16 byte metadata dan 1.920 byte PCM. Permintaan kontrol berkala memperbarui estimasi waktu dan izin. Host menyimpan maksimal 24 blok dan membuang antrean tertinggal. Mode cepat menargetkan 55 ms untuk browser, dengan penambahan adaptif bila tidak cukup. Receiver desktop memberi tambahan 55 ms pada mode cepat untuk mixer. Mode sinkron memakai keluaran virtual VB-CABLE sebagai sumber terpisah dan menjadwalkan monitor lokal serta HP pada 160 ms. Perubahan perangkat default ke kabel yang sama akan menghentikan sesi sinkron untuk mencegah umpan balik.

Salinan WAV lokal memakai empat buffer WinMM dan pengali volume terpisah. Pengujian tidak menjamin waktu identik pada perangkat Bluetooth.

## Keamanan dan privasi

Mode lokal tidak membuka port. Discovery bersifat manual. Host dapat mengumumkan penanda dan sidik jari publik melalui broadcast UDP 4319 selama 60 detik. HP hanya mendengarkan selama tiga detik saat diminta. Hasil perlu dicocokkan dengan layar host sebelum pairing TLS. Host mengikat satu IP privat pada TCP 4318. Kunjungan ke halaman tidak memberikan audio. Permintaan bergabung membuat kredensial acak dengan kode pembanding, terikat ke alamat peminta. Host harus menyetujui sebelum pengiriman. Maksimal 16 sesi termasuk permintaan tertunda. Sesi berakhir setelah 12 detik tanpa permintaan atau saat host diputuskan. TLS 1.3 wajib. Receiver native memeriksa 96 bit awal SHA-256 sertifikat sesi sebelum bergabung. Mode USB mengikat loopback melalui ADB. Batasi penggunaan ke LAN tepercaya.

## Projectkit

Profil go sudah digabung. Jalankan npm run verify dan npm run kit:check:strict. Rilis serta deploy otomatis tetap nonaktif. Prototipe Node di port 4317 terpisah dari desktop.

## Koreksi otomatis

Host WAV membandingkan posisi keluaran yang dilaporkan mixer dengan waktu sejak mulai. Receiver memilih pengukuran dengan perjalanan pulang-pergi terpendek dari 16 sampel terakhir dan memperbarui estimasi selisih jam. Sambungan ulang menghapus estimasi lama.

Desktop membandingkan posisi mixer dengan jumlah frame yang sudah didekode. Browser memakai getOutputTimestamp jika tersedia, dengan outputLatency dan baseLatency sebagai cadangan. Untuk simpangan kecil di atas 2 ms, kedua penerima memperbaiki tempo secara bertahap hingga 1%. Setelah diskontinuitas besar, jadwal ditambatkan ulang. Trim manual ditambahkan di atas koreksi otomatis.

Koreksi tidak mengukur rambatan akustik atau seluruh jeda internal speaker. Loopback tetap memiliki buffer siaran. Keluaran WinMM tambahan tidak menggunakan pengendali sinkronisasi LAN.
