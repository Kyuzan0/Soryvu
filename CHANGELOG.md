# Changelog

Semua perubahan penting pada proyek ini dicatat di file ini.

Format mengikuti [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) dan versi mengikuti [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

<!-- Kategori standar: Added, Changed, Deprecated, Removed, Fixed, Security -->

## [Unreleased]

### Fixed

- Tab Speaker tidak lagi menyimpan ulang kanal saat dibuka. Perangkat kembali ke daftar offline setelah host diputus, dan kegagalan simpan ditampilkan.
- Pembacaan metadata LAN dan pemeriksaan berkala keluaran audio tidak lagi menahan antarmuka. Penghentian audio tidak menunggu pembersihan driver tanpa batas.
- Pisahkan kalibrasi tiap sesi, pertahankan pilihan Pulihkan, cegah penyimpanan hasil yang ditolak, dan cocokkan ulang profil saat perangkat tersambung kembali.
- Sinkronkan indikator kanal dan trim, batasi pulsa uji ke speaker tujuan, validasi kanal impor, serta pertahankan volume default Android jika preferensi belum lengkap.

## [0.6.6] - 2027-01-02

### Added

- **Single-instance desktop:** `mygo.App.RequestSingleInstanceLock()` dan `OnSecondInstance` mencegah `Soryvu.exe` dibuka lebih dari satu kali dan otomatis memulihkan/memfokuskan jendela utama yang sudah berjalan.

### Changed

- **Penerapan profil tanpa mode Sinkron PC + HP:** tombol **Terapkan** / **Terapkan profil** kini selalu aktif kapan saja — menyiapkan koreksi PC, menyimpan kanal L/R ke `devices.json`, dan langsung mengirim trim + kanal ke speaker aktif bila Host LAN berjalan.
- Kartu **Profil Kalibrasi Tersimpan** di **Pengaturan** kini menampilkan `infoBar` status agar hasil klik **Terapkan** langsung terlihat.

### Fixed

- Klik ikon tray dan menu `"Buka Soryvu"` kini memulihkan jendela yang *minimized* (`bringWindowToFront`).
- Ticker desktop saat *minimized* kini di-*throttle* ke ~500 ms (bukan berhenti total) agar deteksi error audio, putus koneksi, selesai track, dan status tray tetap akurat.
- `selectCalibrationProfile()` kini memakai `saveStoreWithRollback()` bila penulisan ke disk gagal.

### Added

- **Single-instance desktop:** `mygo.App.RequestSingleInstanceLock()` dan `OnSecondInstance` mencegah `Soryvu.exe` dibuka lebih dari satu kali dan otomatis memulihkan/memfokuskan jendela utama yang sudah berjalan.

### Changed

- **Penerapan profil tanpa mode Sinkron PC + HP:** tombol **Terapkan** / **Terapkan profil** kini selalu aktif kapan saja — menyiapkan koreksi PC, menyimpan kanal L/R ke `devices.json`, dan langsung mengirim trim + kanal ke speaker aktif bila Host LAN berjalan.
- Kartu **Profil Kalibrasi Tersimpan** di **Pengaturan** kini menampilkan `infoBar` status agar hasil klik **Terapkan** langsung terlihat.

### Fixed

- Klik ikon tray dan menu `"Buka Soryvu"` kini memulihkan jendela yang *minimized* (`bringWindowToFront`).
- Ticker desktop saat *minimized* kini di-*throttle* ke ~500 ms (bukan berhenti total) agar deteksi error audio, putus koneksi, selesai track, dan status tray tetap akurat.
- `selectCalibrationProfile()` kini memakai `saveStoreWithRollback()` bila penulisan ke disk gagal.

## [0.6.5] - 2027-01-02

### Added

- Registri perangkat tersimpan (`Soryvu/devices.json` lewat paket baru `internal/devices`): menyimpan identitas, nama, alias kustom, kanal L/R terakhir, trim referensi, dan waktu terakhir terlihat secara per-perangkat (dipisahkan dari token autentikasi reconnect).
- Bagian **Perangkat Tersimpan (Offline)** di tab **Speaker**: edit **Alias**, atur **Kanal default** L/R, dan **Hapus** riwayat perangkat (dengan modal konfirmasi).
- Identitas persisten (`device.id`) & `FileReconnectStore` (`reconnect.json`) untuk mode **Speaker LAN** desktop (`JoinWithOptions`), serta persistensi setelan lokal Android (`mobile-prefs.json`: `volume`, `trim`, `channel`).

### Changed

- Kartu **Kalibrasi Otomatis** kini selalu tampil di halaman **Host LAN** di luar mode **Sinkron PC + HP**, disertai banner info syarat (hubungkan minimal 1 speaker & aktifkan mode Sinkron) dan penonaktifan aman tombol **Mulai kalibrasi** / **Terapkan profil** saat belum siap.

### Fixed

- `SwapChannels()` kini memanggil `h.updateTrustedMetaLocked(p)` sehingga hasil **Tukar L ⇄ R** tetap bertahan saat speaker menyambung ulang.
- Kanal L/R terakhir dan alias speaker kini otomatis dipulihkan saat speaker diizinkan di seluruh mode (`Siarkan sistem`, `Sinkron PC + HP`, dan WAV).

### Added

- Registri perangkat tersimpan (`Soryvu/devices.json` lewat paket baru `internal/devices`): menyimpan identitas, nama, alias kustom, kanal L/R terakhir, trim referensi, dan waktu terakhir terlihat secara per-perangkat (dipisahkan dari token autentikasi reconnect).
- Bagian **Perangkat Tersimpan (Offline)** di tab **Speaker**: edit **Alias**, atur **Kanal default** L/R, dan **Hapus** riwayat perangkat (dengan modal konfirmasi).
- Identitas persisten (`device.id`) & `FileReconnectStore` (`reconnect.json`) untuk mode **Speaker LAN** desktop (`JoinWithOptions`), serta persistensi setelan lokal Android (`mobile-prefs.json`: `volume`, `trim`, `channel`).

### Changed

- Kartu **Kalibrasi Otomatis** kini selalu tampil di halaman **Host LAN** di luar mode **Sinkron PC + HP**, disertai banner info syarat (hubungkan minimal 1 speaker & aktifkan mode Sinkron) dan penonaktifan aman tombol **Mulai kalibrasi** / **Terapkan profil** saat belum siap.

### Fixed

- `SwapChannels()` kini memanggil `h.updateTrustedMetaLocked(p)` sehingga hasil **Tukar L ⇄ R** tetap bertahan saat speaker menyambung ulang.
- Kanal L/R terakhir dan alias speaker kini otomatis dipulihkan saat speaker diizinkan di seluruh mode (`Siarkan sistem`, `Sinkron PC + HP`, dan WAV).

## [0.6.4] - 2027-01-02

### Added

- Manajemen **Profil Kalibrasi Tersimpan** multi-profil di **Pengaturan**: simpan profil bernama (`Name`), pilih profil aktif (`ui.Select`), perbarui nama/trim/kanal L/R, hapus dengan modal konfirmasi, dan impor multi-profil JSON.
- Pencatatan `LastProfileID` otomatis di `calibration.json` beserta pemuatan profil terakhir saat startup (`LoadProfilesSafe()`).

### Fixed

- Profil kalibrasi terverifikasi (`NeedsConfirm == false`) kini otomatis diterapkan sekali saat perangkat cocok (`matchKey` terurut), dan tombol **Terapkan profil** selalu tersedia.
- `hostCalDriver.RevertTrim()` dan `restoreCalibration()` kini memulihkan trim aktif peer (`initialPeerActive`) alih-alih menghapusnya ke `0`.
- Validasi kesesuaian perangkat (`profileMatchesActive()`) sebelum `Perbarui` menimpa trim/kanal, peringatan ketidakcocokan pada `applySavedProfile()`, rollback `c.store` bila `Save()` gagal (`saveStoreWithRollback()`), serta pencadangan otomatis `.corrupt-*` untuk file `calibration.json` rusak.

### Added

- Manajemen **Profil Kalibrasi Tersimpan** multi-profil di **Pengaturan**: simpan profil bernama (`Name`), pilih profil aktif (`ui.Select`), perbarui nama/trim/kanal L/R, hapus dengan modal konfirmasi, dan impor multi-profil JSON.
- Pencatatan `LastProfileID` otomatis di `calibration.json` beserta pemuatan profil terakhir saat startup (`LoadProfilesSafe()`).

### Fixed

- Profil kalibrasi terverifikasi (`NeedsConfirm == false`) kini otomatis diterapkan sekali saat perangkat cocok (`matchKey` terurut), dan tombol **Terapkan profil** selalu tersedia.
- `hostCalDriver.RevertTrim()` dan `restoreCalibration()` kini memulihkan trim aktif peer (`initialPeerActive`) alih-alih menghapusnya ke `0`.
- Validasi kesesuaian perangkat (`profileMatchesActive()`) sebelum `Perbarui` menimpa trim/kanal, peringatan ketidakcocokan pada `applySavedProfile()`, rollback `c.store` bila `Save()` gagal (`saveStoreWithRollback()`), serta pencadangan otomatis `.corrupt-*` untuk file `calibration.json` rusak.

## [0.6.3] - 2027-01-02

### Added

- 20 ikon SVG baru dan galeri aset (`assets/images/icons.svg`, `tools/assets/gallery.go`). Ikon speaker, keluaran PC, kalibrasi, koneksi, koreksi waktu, dan kanal digunakan di desktop atau Android.
- Kontrol **Volume monitor PC** di **Host LAN** saat mode Sinkron aktif dan badge `PLAY` pada sidebar **Pemutar**.
- Tombol **Lupakan** (dengan modal konfirmasi) pada kartu speaker jarak jauh di tab **Speaker** untuk mencabut akses dan memutuskan sesi secara instan.
- Penyambungan ulang otomatis aman menggunakan **token acak 192-bit terbitan host** (`POST /reconnect/token`, disimpan sebagai hash SHA-256) dengan masa berlaku tetap **24 jam** sejak persetujuan (`X-Reconnect-Token`) dan persistensi sisi Android (`reconnect.json` via `JoinWithOptions`).

### Changed

- **Host LAN** menjadi halaman awal desktop dengan urutan sidebar `Utama` (`Host LAN`, `Speaker`, `Speaker LAN`) dan `Alat & Sistem` (`Pemutar`, `Pengaturan`).
- Kartu speaker diurutkan deterministik berdasarkan nama, IP, dan kode (`ActivePeers()`).
- Saat aplikasi dibuka atau sebelum unduhan baru, updater membersihkan paket versi terpasang, versi lama, dan paket kedaluwarsa (`soryvu-update-<angka>`) tanpa menghapus folder secara rekursif.

### Security

- Auto-reconnect tidak lagi memakai `X-Device-Id` sebagai bukti otorisasi; token reconnect terpisah hanya diberikan sekali setelah persetujuan manual dan masa berlaku 24 jam tidak diperpanjang oleh disconnect/reconnect/perubahan metadata.
- Identitas dan store reconnect Android dioper sebelum goroutine jaringan dimulai (`JoinWithOptions`) untuk mencegah race condition koneksi awal.
- Migrasi installer Windows (`scripts/soryvu-installer.nsi`) tidak lagi menjalankan `Uninstall.exe` dari `%LOCALAPPDATA%` sebagai administrator, memeriksa *reparse point* sebelum menghapus berkas lama, dan hanya membersihkan registrasi `HKCU` bila biner lama terbukti sudah terhapus.

## [0.6.2] - 2027-01-01

### Added

- **Tab baru `Speaker`** (`speakers_ui.go`, `internal/lan/channel.go`, `mobile/main.go`) (Issue #15):
  - Mixing PCM `Stereo | Kiri | Kanan | Mono` di sisi Host (`/stream`, `/frame` WAV, dan `monitor` PC) sehingga instan & kompatibel dengan APK lama maupun browser `receiver.html`.
  - Field opsional `channel` pada `CalCommand` agar Android menampilkan `"Kanal diatur host: …"` tanpa filter ganda, sekaligus tidak menimpa trim manual.
  - Tombol **Uji** (nada ping 220 ms khusus per perangkat tanpa mengganggu mode kalibrasi/siaran), tombol **Tukar L ⇄ R**, dan penyimpanan `channels` di `calibration.json`.
- Kartu **Profil Kalibrasi Tersimpan** di halaman **Pengaturan** (`network.go`) agar Ekspor/Impor JSON & Buka folder dapat diakses kapan saja (Issue #15).

### Changed

- Perbaikan UI/UX desktop (`main.go`, `theme.go`, `network.go`, `calibrate_ui.go`, `confirm.go`, `internal/update/controller.go`, `DESIGN.md`) (Issue #15):
  - Sidebar active state bergaya WinUI 3 (`colorAccentTint` + bar vertikal kiri 3 px) dan tombol *disabled* berwarna netral gelap.
  - Kartu `Kalibrasi Otomatis`: sembunyikan `manualNote` kosong, normalkan `-0.0 ms → +0.0 ms`, ubah daftar hasil menjadi tabel 4 kolom sejajar (`PERANGKAT | AWAL | TRIM | UJI`), dan ringkas path dengan tombol `Buka folder`.
  - Halaman `Host LAN` lebih padat (`Koreksi PC` + tombol `−40 ms`/`Reset` sebaris, daftar nama speaker aktif + tombol `Atur L/R`).
  - Halaman `Pemutar`: hapus duplikasi `PCM 16-bit`, tambah *empty state* waveform, dan badge tujuan keluaran (`Lokal saja` / `Siar ke N speaker`).
  - Tombol pembaruan disederhanakan menjadi `Cek pembaruan`, `confirm.go` memakai warna merah semantik untuk `danger=true`, dan ticker UI dilewati saat jendela diminimalkan.

### Fixed

- Memisahkan `InfoBar` `Host LAN` vs `Speaker LAN` (`rxLine`/`rxLineKind`) sehingga `Speaker LAN` tidak lagi menampilkan status milik Host (Issue #15).

## [0.6.1] - 2027-01-01

### Added

- **Ekspor & Impor JSON hasil kalibrasi** (`calibrate_ui.go`, `internal/calibrate/profiles.go`): tombol **Ekspor JSON** (`mygo.Dialog.Save`, skema `soryvu-calibration-v1`) dan **Impor JSON** (`mygo.Dialog.Open`) dengan validasi penuh (`Profile.Validate()`), batas ukuran 1 MB, serta tampilan path profil lokal (`%APPDATA%\Soryvu\calibration.json`) (PR #13).

### Changed

- **Lokasi instalasi Windows dipindah ke `C:\Program Files\Soryvu`** via skrip NSIS per-machine (`scripts/soryvu-installer.nsi`, `scripts/build-soryvu.ps1`, `HKLM` 64-bit, elevasi UAC, migrasi dari `HKCU` lama tanpa menghapus data `%APPDATA%\Soryvu\`) (PR #13).
- Nama aplikasi Android disederhanakan menjadi **`Soryvu`** (`slug: soryvu-mobile`) di `mobile/mygo.json` (PR #13).

### Fixed

- Menyelaraskan key `lastErrorMs` pada `calibration.json` menggunakan `ProfileID` stabil (bukan `Code` pairing sementara) dan menangkap `PCOutputID`/`PCOutputName` langsung saat pengukuran (`internal/calibrate/runner.go`, `calibrate_ui.go`) (PR #13).
- Penulisan disk atomik & durable (`os.CreateTemp` + `fsync` + `Chmod(0600)` + `os.Rename`), rollback state in-memory bila `Save()` gagal saat hapus profil, serta peringatan bila `calibration.json` gagal dibaca saat startup (PR #13).

## [0.6.0] - 2027-01-01

### Added

- **Kalibrasi Otomatis Speaker** (Desktop & Android, pure-Go tanpa dependency eksternal baru) (PR #10, #11, #12):
  - Paket DSP `internal/calibrate` (`dsp.go`, `session.go`, `profiles.go`, `runner.go`) dengan chirp log-sweep 48 kHz (`500–6000 Hz`, `40 ms`), pilot wake-up, FFT korelasi silang, jadwal berselang-seling (`TurnMS 750 ms`, `GuardMS 250 ms`), solver trim aman (`PC -50..+350 ms`, `HP -10..+350 ms`), perekaman mikrofon fisik in-RAM (mengecualikan `CABLE Output`), jeda verifikasi `1200 ms`, 1× *closed-loop fine-tune* otomatis saat sisa error `> 5 ms`, auto-rollback, dan penyimpanan profil lokal (`calibration.json`).
  - Masking per-peer di `/stream` dan hook buffer `StartCapture` (`internal/lan/calibration.go`, `capture_windows.go`, `stream.go`, `host.go`) tanpa menutup capture device maupun menaikkan `epoch` (kompatibel untuk pengukuran APK lama & browser `receiver.html`).
  - Protokol TLS opsional & backward-compatible (`POST /calibrate/hello` + field opsional `cal` pada `/frame`) untuk auto-apply trim ke Android `v0.6.0+` dengan auto-revert saat sesi sementara kedaluwarsa (`internal/lan/receiver.go`, `mobile/main.go`).
  - Antarmuka **Kalibrasi Otomatis** di `Host LAN` (`calibrate_ui.go`, `network.go`) lengkap dengan pemilih mikrofon fisik, tabel hasil per speaker (`Awal | Trim | Uji`), indikator latensi total + peringatan lip-sync, **Simpan profil**, **Pulihkan**, **Terapkan profil**, dan **Hapus profil**.
- **Modal konfirmasi in-app** (`ui.Dialog` Fluent Dark) untuk tindakan berisiko: `Hapus profil`, `Pulihkan`, `Putuskan`, dan `Hentikan siaran` di Desktop (`confirm.go`, `network.go`, `calibrate_ui.go`), serta `Tutup host` dan `Putuskan` di Mobile (`mobile/main.go`) (PR #12).

### Fixed

- Auto-clear trim `Sinkron PC + HP` pada HP saat pindah ke `Siarkan sistem` tanpa menghapus profil tersimpan (`network.go`) (PR #12).
- Menampilkan nama model Android (`getprop ro.product.model`) dan fallback `Speaker <IP>` di desktop agar perangkat tidak lagi tampil ganda sebagai `localhost` (`mobile/main.go`, `calibrate_ui.go`, `network.go`) (PR #12).
- Menaikkan batas antrean `t.queue` di `internal/lan/playback.go` dari `56` ke `80` paket (`800 ms`) agar `SharedLead (160 ms) + trim (+350 ms)` memiliki headroom aman terhadap *packet eviction* (PR #11).
- Menyertakan alasan penolakan spesifik pada error `ErrTooFewPulses` (`internal/calibrate/session.go`) (PR #12).

## [0.5.5] - 2027-01-01

### Added

- Koreksi waktu speaker PC −80 hingga +350 ms saat `Sinkron PC + HP`, dengan preset `−40 ms` dan reset `0 ms` tanpa menghentikan siaran.

### Fixed

- Menghapus penghitungan ganda `+40 ms` pada pemanggilan `t.follow(time.Now().UnixMilli()+t.clock, pos)` di `internal/lan/playback.go` agar `advance()` tidak terkunci pada koreksi `484 → 480` terus-menerus (mengurangi treble, pitch -0,83%, dan keterlambatan frame mixer) (Issue #7).
- Memisahkan loop heartbeat HTTP `500 ms` di `internal/lan/receiver.go` ke goroutine terpisah dengan `atomic.Int64` (`clockShift`, `lastData`) sehingga lonjakan latensi HTTP di Wi-Fi tidak memblokir konsumsi paket audio di channel `frames` (Issue #7).

## [0.5.4] - 2026-12-31

### Fixed

- Menghapus drift buffer adaptif `reserve` (0–60 ms per speaker) pada mode `Siarkan sistem` dan menggantinya dengan target timestamp global tetap (`+55 ms`) yang identik antara penerima native (Desktop/Android) dan browser.
- Menyelaraskan referensi waktu `t.follow(now + t.clock + 40, pos)` dengan lookahead `+40 ms` milik `timeline.Read`, memakai pembulatan `math.Round(clock.offset)`, menambahkan warmup sinkronisasi jam 5 probe cepat (`25 ms`), dan mempercepat heartbeat `stream()` menjadi `500 ms`.

## [0.5.3] - 2026-12-31

### Changed

- Modal pembaruan di Desktop dan Mobile kini memakai **modal in-app `ui.Dialog`** bertema Fluent Dark mint `#53D9B0` (catatan rilis bersih tanpa simbol Markdown mentah, badge versi & ukuran, tombol `Lewati versi` / `Nanti` / `Unduh`, dan modal verifikasi Ed25519) menggantikan popup OS `mygo.Dialog.Message`.
- Pesan status ringan (mis. versi terbaru, error/rate-limit) tampil sebagai **`InfoBar` inline** berbasis severity di kartu Pembaruan Aplikasi.
- Pemeriksaan pembaruan menambahkan fallback otomatis ke redirect publik `github.com/Kyuzan0/Soryvu/releases/latest` saat `api.github.com` mengembalikan `HTTP 403`/`429` (limit 60 req/jam).

## [0.5.2] - 2026-12-31

### Fixed

- Klien native dan browser kini otomatis terputus saat host mati (12 detik) atau seketika saat sidik jari TLS berubah akibat host dimulai ulang.
- Status `Reconnecting` tampil dengan warna peringatan (kuning) dan error dengan warna merah pada Desktop dan Mobile, tidak lagi menggantung di hijau `Terhubung`.
- Timeout `POST /leave` dipersingkat menjadi `400 ms`, `h.ring[0]` dikosongkan saat buffer bergeser, dan `interpolate()` dilindungi guard input kosong/tidak valid.
- Prototipe `server.js` membatasi byte aktual unggahan chunked 32 MiB, meng-cache `index.html`, menambahkan header CSP/`nosniff`, dan `index.html` melindungi `decodeURIComponent`.
- Tombol **Muat ulang** daftar speaker WAV tambahan di Desktop kini reaktif (`outputVer`), serta Mobile dilengkapi `statusKind` severity dan tombol **Salin tautan host**.

## [0.5.1] - 2026-12-31

### Fixed

- Updater melaporkan pesan error spesifik (tanda tangan Ed25519, ukuran, disk) dan membuat direktori cache/preferensi otomatis (`os.MkdirAll`).
- Validasi `Host.File()` mencegah panic akibat `offset` negatif atau `rate`/`channels` tidak valid; batas maks. 2 permintaan `/join` *pending* per IP.
- `Mirror.Stop()` dilindungi `sync.Once`; ticker desktop `main.go` dan goroutine beacon `announce()` berhenti bersih.
- Heartbeat `stream()` menangani `HTTP 403` langsung, buffer `t.queue` dibersihkan saat dibuang, record SRV DNS dibatasi maks. 6, dan `Join()` menormalisasi spasi/skema `https://`.
- Host WAV mobile memeriksa `Player.Err()` dan menonaktifkan `Izinkan`/`Tolak` saat tidak ada permintaan pending.
- Skrip `build:local` memakai `powershell` dan `build-soryvu.ps1` mendeteksi versi Android `build-tools` terbaru secara dinamis.

## [0.5.0] - 2026-12-31

### Added

- Aset visual Soryvu: ikon aplikasi (`resources/icon.png`), 34 ikon UI monokrom, 4 ikon system tray (`idle`, `playing`, `hosting`, `synced`), banner README, tombol unduh, social preview GitHub, dan generator `tools/assets`.
- System tray dinamis di desktop Windows dengan menu kontrol cepat (Buka Soryvu, Putar / Jeda, Berhenti, Putuskan sesi LAN, Keluar).

### Added

- Aset visual Soryvu: ikon aplikasi (`resources/icon.png`), 34 ikon UI monokrom, 4 ikon system tray (`idle`, `playing`, `hosting`, `synced`), banner README, tombol unduh, social preview GitHub, dan generator `tools/assets`.
- System tray dinamis di desktop Windows dengan menu kontrol cepat (Buka Soryvu, Putar / Jeda, Berhenti, Putuskan sesi LAN, Keluar).

### Changed

- Redesign UI desktop bergaya WinUI 3 Fluent Dark dengan tema mint `#53D9B0`, material Windows 11 Mica, custom draggable title bar, Sidebar 4 halaman (Pemutar, Host LAN, Speaker LAN, Pengaturan), dropdown `ui.Select`, `ui.Segmented`, `ui.Switch`, tombol Salin URL, dan `InfoBar` berbasis severity.
- Redesign UI mobile (Android) seragam dengan tema Fluent Dark mint `#53D9B0`, safe-area header dengan badge status reaktif, hierarki tombol Primary/Secondary/Danger, kontrol `ui.Segmented` untuk kanal speaker, dan `ui.Switch` untuk pembaruan otomatis.
- Folder docs/ disimpan lokal. Pemeriksaan proyek dan tes ProjectKit dapat dijalankan dari clone publik tanpa folder tersebut.

### Fixed

- Ikon mode header desktop kini memakai signal reaktif `role` agar selalu sinkron dengan status LAN.

## [0.4.0] - 2026-12-31

### Distribution

- Rilis publik pertama untuk Windows x64 dan Android ARM64 memakai kunci distribusi permanen. Pasang manual jika sebelumnya memakai build uji.

### Updates

- Pemberitahuan update otomatis, catatan rilis, pengingat, lewati versi dan unduhan dengan progres pada Windows dan Android.
- Verifikasi tanda tangan Ed25519 per aset sebelum instalasi, cek ulang saat memasang, dan blokir instalasi selama sesi audio.

### Fixed

- Inisialisasi ProjectKit menyelaraskan manifest tambahan saat mereset changelog. Pemeriksaan versi menolak manifest tambahan tanpa versi.

## [0.3.0] - 2026-12-31

### Distribution

- Versi Windows dan Android mengikuti changelog. Tombol cek pembaruan menggunakan GitHub Releases publik. Build distribusi menghasilkan installer, APK bertanda tangan dan SHA-256.

### Discovery

- Host Windows dan Android mengumumkan kehadiran selama 60 detik hanya atas perintah pengguna. Android mencari selama 3 detik saat tombol ditekan. Sambungan tetap memakai TLS dan persetujuan host.

### Security

- TLS wajib dan pemeriksaan sidik jari host native. Receiver lama perlu diperbarui.

### Fixed

- Monitor PC, batas trim live, pemulihan stream dan status pemutaran Android.

### Added

- Host WAV Android, pilihan kanal audio, pencarian DNS lokal dan koneksi loopback USB via ADB.
- Buffer adaptif untuk jalur langsung, saran trim kalibrasi dan tes Go dalam verifikasi lokal.

## [0.2.0] - 2026-12-31

### Receiver Android

- Receiver LAN MyGo Native dengan kontrol media, jeda lokal, trim dan pemulihan koneksi melalui mesin Go yang sama.

### Perencanaan

- Rencana receiver native Android dengan pemutaran layar terkunci di docs/planning/MOBILE.md.

### Latensi siaran

- Blok PCM biner 10 ms dan antrean adaptif browser menggantikan polling blok 80 ms pada audio sistem.
- Mode Sinkron PC + HP dengan VB-CABLE, monitor lokal, indikator sinyal dan pintasan mixer.

### Changed

- Koreksi waktu LAN otomatis pada pemutar desktop dan browser. Slider mengatur selisih tambahan.

### Added

- Host LAN dengan persetujuan, streaming WAV dan sistem, receiver desktop dan browser.
- Keluaran WinMM tambahan dan alat ukur kalibrasi stereo.

### Added

- Pemutar WAV desktop MyGo Native dengan pulsa uji, volume lokal dan pengujian WASAPI.

## [0.1.0] - 2026-12-31

### Added

- Inisialisasi proyek Soryvu.
