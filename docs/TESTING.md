# Strategi pengujian

Pilih baris sesuai [profil](STACK-PROFILES.md). Isi perintah nyata di AGENTS.md dan jalankan pemeriksaan rutin yang sama di lokal dan CI melalui `npm run verify`. Catat hasil dan kendala di [STATUS.md](../STATUS.md).

| Profil | Skenario berhasil | Skenario gagal atau batas |
| --- | --- | --- |
| node | Unit aturan bisnis dan kontrak respons API | Input kosong, izin ditolak, layanan tidak tersedia |
| react | Render, navigasi keyboard, alur utama di browser | Loading, data kosong, kegagalan jaringan, layar sempit |
| cloudflare | Request Worker dengan binding lokal | Binding hilang, timeout, respons upstream gagal |
| monorepo | Tes per paket dan kontrak web/API | Versi kontrak berbeda, migrasi gagal di database sementara |
| laravel | Feature test dan migrasi pada database uji | Validasi gagal, akses lintas pengguna ditolak, rollback |
| extension | Pertukaran pesan dengan native host | Izin dicabut, host tidak terpasang, pesan tidak valid |
| go | `go test ./...` untuk layanan/handler | Timeout context, input tidak valid, error dependensi |
| python | `pytest` untuk logika inti dan CLI | Dependency hilang, input rusak, exit code nonzero |
| desktop | Build UI + pengujian alur inti aplikasi | IPC gagal, izin OS ditolak, pembaruan artefak rusak |
| custom | Alur utama sesuai PRD | Pemulihan setelah kegagalan dependensi |

## Isian proyek

- Alur prioritas dan kriteria penerimaan dari PRD — TBD
- Data sintetis, layanan tiruan dan cara reset lingkungan uji — TBD
- Perintah satu tes, seluruh tes, build dan pemeriksaan sebelum rilis — TBD
- Matriks OS, browser dan versi runtime yang didukung — TBD
- Penanggung jawab dan bukti hasil CI — TBD

Gunakan database uji terisolasi untuk migrasi dan simulasi pemulihan. Pisahkan deploy dan perubahan data produksi dari tes rutin. Sebelum membagikan laporan, periksa agar log, rekaman browser, dan screenshot bebas data sensitif.

## Soryvu Windows

Jalankan dari PowerShell di direktori proyek. Pengujian WASAPI memakai volume aplikasi nol. Ini memeriksa perangkat dan posisi pemutaran. Dengarkan pulsa uji terpisah untuk mengecek keluaran fisik.

```powershell
go test ./...
go vet ./...
go mod verify
$env:SORYVU_AUDIO_TEST='1'
$env:SORYVU_PREVIEW='1'
go test -count=2 ./...
go test -c -o build/window-test.exe .
$env:SORYVU_WINDOW_TEST='1'
./build/window-test.exe
./build/window-test.exe
Remove-Item Env:SORYVU_WINDOW_TEST,Env:SORYVU_AUDIO_TEST,Env:SORYVU_PREVIEW
npm run verify
npm run kit:check:strict
```

Uji jendela memeriksa judul, ukuran dan visibilitas, lalu menutup jendela. Pratinjau disimpan di build/preview.png. Simulasi kegagalan keluaran harus menghentikan kemajuan dan memungkinkan pengguna mencoba lagi. Sampel yang sudah masuk buffer boleh selesai setelah jeda.

## Integrasi LAN

Gunakan terminal terpisah dengan Python Playwright dan Edge. Tes membuka host sementara di IP privat dan menguji loopback tanpa menyimpan audio. Uji browser memakai HTTPS lokal dan pengontrol pengujian loopback terpisah. Jangan aktifkan SORYVU_WINDOW_TEST untuk pengujian ini.

```powershell
$env:PATH="C:\msys64\ucrt64\bin;C:\msys64\usr\bin;"+$env:PATH
$env:SORYVU_AUDIO_TEST=1
$env:SORYVU_PAIR_TEST=1
$env:SORYVU_LOOPBACK_TEST=1
$env:SORYVU_BROWSER_TEST=1
go test -race -count=1 -p 1 -timeout 75s ./...
```

Kalibrasi fisik mengikuti [panduan](../README.md). Ulangi pada Ethernet, Wi-Fi dan jaringan campuran. Laporkan jumlah pulsa, p95, maksimum, drift dan koreksi manual untuk tiap konfigurasi.

Bila port host pada adaptor utama sedang dipakai, isi SORYVU_TEST_IP dengan alamat IPv4 privat lain milik mesin uji. TestClockRouteChange memeriksa peralihan jaringan dan pencilan, TestClockSlew mensimulasikan selisih dua arah dan pergeseran jam, TestHostOutputLag memeriksa koreksi pemutar host, dan TestManualTrimPreserved menguji trim tambahan. Tes browser memeriksa penyesuaian tempo dan penyambungan ulang.

## Streaming waktu nyata

Pada mesin Windows dengan VB-CABLE aktif dan speaker fisik sebagai default, set SORYVU_CABLE_TEST=1 untuk menguji pulsa melalui WinMM menuju CABLE Input dan WASAPI. Monitor lokal dibisukan saat tes. TestLiveLatency memeriksa penjadwalan 1.000 blok per mode. Tes browser mengukur antrean Web Audio setelah penerimaan data. Nilai itu tidak mencakup keseluruhan latensi perangkat.

## Pemeriksaan receiver Android

- Jalankan go test ./... dan go vet ./... untuk uji receiver, jeda lokal, status media, dan regresi desktop.
- Verifikasi APK menggunakan apksigner verify, aapt dump badging dan aapt dump xmltree. Periksa ARM64, ID paket, versi, izin layanan media dan manifest layanan.
- Jalankan adb devices -l sebelum mencoba instalasi. Uji layar terkunci, kontrol media, putus jaringan dan sinkronisasi fisik mengikuti [rencana mobile](planning/MOBILE.md).
