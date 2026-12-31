# Product Backlog — Soryvu

[Produk](../../PRD.md) · [Desain](../../DESIGN.md) · [Sprint 01](sprints/sprint-01.md)

| ID | Kebutuhan | Hasil dan sisa validasi |
| --- | --- | --- |
| S01 | MyGo Native | Build dan siklus jendela lulus |
| S02 | Projectkit | Tergabung, publikasi nonaktif |
| S03 | Playback lokal | WAV, volume dan kontrol lulus |
| S04 | Persetujuan LAN | Izinkan, tolak, kedaluwarsa lulus |
| S05 | Streaming | Dua sesi PC dan dua browser lulus pada mesin yang sama |
| S06 | Sinkronisasi fisik | CLI diuji sintetis. Perlu rekaman 600 pulsa di dua speaker |
| S07 | Gangguan | Putus singkat, sambung ulang dan masuk terlambat lulus. Belum ada pengukuran jaringan padat |
| S08 | Audio sistem | Loopback Windows menghasilkan blok PCM. Perlu validasi gema fisik |
| S09 | Penerima ponsel | Web Audio diuji di Edge dengan viewport sentuh. Perlu uji Chrome ponsel |
| S10 | Bluetooth dan kabel | Keluaran WAV tambahan WinMM lulus pada perangkat lokal. TLS via loopback ADB tersedia. Perlu uji Bluetooth PAN, USB dan tethering nyata. RFCOMM langsung belum tersedia |

## Receiver native · target versi TBD

[Rencana dan kriteria penerimaan](MOBILE.md) · Implementasi dan validasi Android berjalan.

| ID | Prioritas | Item | Status |
| --- | --- | --- | --- |
| M01 | P0 | Validasi toolchain dan APK minimal | APK debug arm64 dibangun dan diverifikasi. Instalasi menunggu HP |
| M02 | P0 | Receiver LAN Android dan pemisahan tes Windows | Receiver dan regresi LAN lulus di PC. Uji Android tertunda |
| M03 | P0 | Pemutaran saat layar terkunci dan kontrol media | Kontrol media terpasang. Uji layar terkunci tertunda |
| M04 | P0 | Pemulihan jaringan, audio focus dan pengukuran PC–HP | Jeda dan lanjut lulus di PC. Uji fisik tertunda |
| M05 | P1 | APK uji internal dan regresi platform | APK dan SHA-256 tersedia. Uji instalasi tertunda |
