# Status — Soryvu

2 Januari 2027 · Rilis publik `v0.7.1` (Windows x64 & Android ARM64)

## Rencana

- Selesai · v0.7.1 · Opsi C Android (4 tab *Siarkan / Speaker / Terima / Setelan*, 7 palet warna persisten, QR host via `github.com/skip2/go-qrcode`, tampilan stereo, mini player, jeda LAN) dan mode jeda siaran HP (`Cepat` 85 ms / `Stabil` 110 ms) di-merge ke `main` dan dirilis. Volume individual, tes nada jarak jauh, dan uji fisik HP tetap menjadi tindak lanjut.

- Selesai · v0.7.0 · Android sebagai sumber audio LAN (`docs/planning/ANDROID-HOST.md`, backlog AH01–AH06) di-merge ke `main` dan dirilis (plugin `mobile/playbackcapture`, session manager `mobile/capture.go`, discovery desktop `lan.Nearby()`, konsolidasi `FileReconnectStore`, kontrol multispeaker Host Android, serta 14 perbaikan audit). Pengukuran fisik jangka panjang & kalibrasi otomatis Android Host tetap dicatat sebagai tindak lanjut.

- Selesai · v0.6.7 · Stabilitas desktop, kalibrasi langsung mode **Siarkan sistem**, dan perapian `CHANGELOG.md` sudah di-merge ke `main` dan dirilis (`abae9cc`).

**Selesai · Audit logika v0.6.6** — docs/AUDIT-LOGIC-v066.md dan docs/logic-regression-v066.patch berisi 12 skenario bermasalah dan satu kontrol. Perbaikan dan tes ada di branch stabilitas.

**Selesai · Audit desktop v0.6.6** — Hang Speaker direproduksi pada kanal offline non-Stereo. Laporan dan patch uji lokal di docs/AUDIT-DESKTOP-v066.md dan docs/desktop-hang-v066.patch. Regresi ditutup oleh tes UI dan jendela Windows di branch stabilitas.

**Selesai · v0.6.6** — Penerapan profil langsung tanpa mode Sinkron PC + HP (menyiapkan koreksi PC, menyimpan kanal ke `devices.json`, mengirim ke speaker aktif, `infoBar` di kartu Pengaturan), single-instance desktop (`RequestSingleInstanceLock` + `OnSecondInstance`), restore jendela minimized dari tray, throttle ticker ~500 ms saat minimized, dan rollback `selectCalibrationProfile()`.

**Selesai · v0.6.5** — Registri perangkat tersimpan (`internal/devices`, `devices.json`, alias & kanal default offline di tab **Speaker**), identitas & reconnect store desktop **Speaker LAN**, persistensi preferensi lokal Android (`mobile-prefs.json`), perbaikan `SwapChannels()` sync metadata trusted, dan kartu **Kalibrasi Otomatis** selalu tampil di luar mode Sinkron dengan info syarat speaker tersambung.

**Selesai · v0.6.4** — Perbaikan alur kalibrasi (auto-apply profil cocok, pemulihan trim peer akurat via `initialPeerActive`, rollback `saveStoreWithRollback()`, validasi `profileMatchesActive()`, recovery `.corrupt-*`) dan manajemen **Profil Kalibrasi Tersimpan** multi-profil (`LastProfileID`, pilih/simpan/perbarui/hapus) di halaman **Pengaturan** (PR #21).

**Selesai · v0.6.3** — Menggabungkan #17 (urutan speaker deterministik), #18 (cleanup updater non-rekursif), #20 (`Host LAN` sebagai halaman awal, badge `PLAY`, `preview_test.go`), aset SVG `e200ebe`, slider **Volume monitor PC**, perbaikan keamanan #19 (token reconnect 192-bit terbitan host, hash SHA-256, TTL tetap 24 jam, tombol **Lupakan**, `JoinWithOptions` + `reconnect.json`), dan migrasi aman #14 (`scripts/soryvu-installer.nsi` tanpa eksekusi biner `%LOCALAPPDATA%` sebagai admin, cek reparse point, verifikasi penghapusan sebelum bersihkan `HKCU`).

**Selesai · v0.6.2 (lokal, Unreleased)** — 20 ikon baru, integrasi desktop dan Android, galeri 54 ikon di assets/images/icons.svg dan ZIP lokal build/Soryvu-assets.zip. Belum dipublikasikan.

**Selesai · v0.6.2** — Tab baru **`Speaker`** dengan kontrol L/R/Stereo/Mono per perangkat (Opsi C Hybrid), tombol **`Uji`** ping 220 ms, **`Tukar L ⇄ R`**, persistensi kanal di `calibration.json`, indikator kanal host di Android, serta perbaikan UI/UX desktop P0–P2 (Issue #15, PR #16).

**Selesai · v0.6.1** — Penyimpanan profil kalibrasi atomik (`fsync` + `rename`), key `lastErrorMs` stabil (`ProfileID`), **Ekspor/Impor JSON**, installer Windows **`C:\Program Files\Soryvu`** (`scripts/soryvu-installer.nsi`, `HKLM` 64-bit, UAC), dan nama Android **`Soryvu`** (PR #13).

**Selesai · v0.6.0** — Kalibrasi otomatis speaker, masking per-peer `/stream`, protokol TLS backward-compatible (`POST /calibrate/hello` + `cal` di `/frame`), modal konfirmasi in-app untuk seluruh tindakan berisiko (Desktop & Mobile), auto-clear trim saat pindah ke `Siarkan sistem`, dan perbaikan label model Android (PR #10, #11, #12).

**Berjalan · Uji sinkron v0.5.5** — Volume Soryvu 0 membisukan PC saja. PC terdengar terlambat. Build uji build/signed-trim-test terbuka dengan koreksi lokal −80 hingga +350 ms. Bandingkan 0 dan −40 ms dengan koreksi HP nol. Publikasi ditahan, bangun dan tanda tangani ulang paket Windows setelah uji dengar.

**Selesai · Issue #7 / PR #8 (`da75163`)** — Menghapus double-counting `+40 ms` pada `t.follow()` di `internal/lan/playback.go` dan memisahkan loop heartbeat HTTP `500 ms` di `internal/lan/receiver.go` ke goroutine terpisah (`clockShift`/`lastData` atomik). Paket lokal v0.5.5 bertanda tangan selesai dibangun. Hasil dengar dengan dua HP lebih baik, tetapi mode cepat masih terdengar terpisah dari PC. Publikasi ditunda.

**Selesai · Audit kualitas suara v0.5.4** — Laporan lokal di docs/AUDIO-QUALITY.md. Pengukuran akustik nyata masih terbuka.

**Selesai · v0.5.4** — Perbaikan sinkronisasi audio mode `Siarkan sistem` (Issue #5, PR #6): target global tetap `+55 ms` tanpa drift `reserve` per perangkat, referensi `t.follow()` selaras `+40 ms`, pembulatan `math.Round(clock.offset)`, warmup jam 5 probe, dan heartbeat `500 ms`.

**Selesai · v0.5.3** — Modal pembaruan in-app (`ui.Dialog`), `InfoBar` inline berbasis severity, dan fallback redirect publik `releases/latest` saat `api.github.com` terkena rate-limit `403`/`429`.

**Selesai · v0.5.2** — Auto-disconnect klien native & browser saat host mati (12 detik) atau restart (sidik jari TLS berubah), status visual `Reconnecting` (kuning), pengosongan `h.ring[0]`, guard `interpolate()`, pengamanan `server.js`/`index.html`, dan tombol **Salin tautan host** di mobile (Issue #3, PR #4).

**Selesai · v0.5.1** — Perbaikan hasil audit codebase (Issue #1, PR #2): error spesifik updater + `os.MkdirAll`, validasi `Host.File()`, batas pending `/join` per IP, `sync.Once` di `Mirror.Stop()`, cleanup ticker desktop & beacon, deteksi dinamis Android `build-tools`, dan `powershell` di `build:local`.

**Selesai · v0.5.0** — Aset visual (`resources/icon.png`, 34 ikon UI, 4 ikon tray, banner, social preview), system tray dinamis, serta redesign UI WinUI 3 Fluent Dark (Desktop & Mobile).

**Selesai · Dokumentasi & Lisensi** — Penyelarasan `LICENSE` (MIT · Copyright 2026 Kyuzan0), `README.md`, `README.id.md`, `PRD.md`, `DESIGN.md`, `CONTRIBUTING.md`, `STATUS.md`, `docs/TECH-STACK.md`, dan `docs/VERSIONING.md`.

## Progres

**Selesai · Review lokal [PR #8](https://github.com/Kyuzan0/Soryvu/pull/8) · kandidat v0.5.5** — Pada 518405c, tes follow tetap hijau saat playback.go lama digunakan. Tes pemanggil diperkuat di c572731. Uji akustik Android masih terbuka.

- **Validasi fisik lintas perangkat** masih terbuka: pengukuran akustik 10 menit dengan `calibrate.exe`, pemutaran layar terkunci Android 30 menit, USB ADB, dan Bluetooth PAN.
- **Implementasi S01–S10 & M01–M05** sudah tersedia pada rilis publik `v0.5.4` (iOS dikecualikan dari rencana).

## Kendala

- v0.5.5 — Pengguna mendengar suara PC dan kedua HP masih terpisah saat Siarkan sistem. Jalur PC langsung mendahului jadwal receiver. VB-CABLE terdeteksi aktif. Uji pembanding Sinkron PC + HP diperlukan. Jangan terbitkan sampai hasil dengar diterima.

- Pengujian otomatis `go test -race ./...` di host Windows ini terkendala inisialisasi ThreadSanitizer (`error code: 87`).
- Pengukuran fisik 2 perangkat nyata tetap memerlukan perangkat Android fisik & perekam stereo.

## Verifikasi

- Opsi C · `npm run verify` (termasuk `go test ./...` dan `go vet ./...`), preview native `SORYVU_PREVIEW=1 go test ./mobile -count=1`, `git diff --check` dan `go tool mygo build -platform android/arm64 -o build/option-c/mobile ./mobile` lulus. APK/AAB debug. Tes tujuh palet, navigasi, trim dan jeda/lanjut lulus. ADB tidak mendeteksi perangkat untuk uji fisik.

- Jeda HP · npm run verify dan build MyGo Android ARM64 debug serta Windows x64 lulus. TestMobilePresentationOnWire memeriksa target 85/110 ms dan regresi Windows 110/160 ms. Belum ada pemasangan atau uji akustik.

- Audit host Android · npm run verify, go test -count=1 ./... dengan SORYVU_PREVIEW=1, build MyGo Windows amd64 dan APK debug ARM64 0.6.7 lulus. Manifest APK diperiksa dengan aapt. Tes ProjectKit sempat gagal karena lock Gradle, lulus setelah cache .mygo dikecualikan dari salinan fixture. Belum ada instalasi atau pengukuran fisik. Lanjutkan uji izin, layar terkunci, Stop dan selisih akustik dua penerima.

- Audit host Android · `go test -count=1 ./internal/lan ./mobile` lulus di Windows. Penangkapan audio aplikasi dan perilaku layar terkunci belum diuji di perangkat karena jalur tersebut belum tersedia.

- ADB · `adb devices -l` mendeteksi Redmi Pad SE (Android 15, ARM64). `pm list packages -u` dan `pm path --user 0 local.soryvu.receiver` tidak menemukan Soryvu. APK lokal v0.6.7 ARM64 tersedia. Uji akustik belum dijalankan.

- Siarkan sistem · `npm run verify` (termasuk `go test ./...` dan `go vet ./...`) dan build MyGo Windows amd64 lulus. Simulasi menguji acuan Windows, pemisahan profil dan pembersihan trim. Uji mikrofon fisik belum dijalankan karena sesi dengar belum dimulai.

- npm run verify, git diff --check, tes jendela Windows native dan tiga putaran regresi akhir lulus. MyGo Windows x64 portabel (ZIP berisi EXE dan icon.png) serta Android ARM64 debug berhasil dibangun. apksigner verify dan aapt2 mengonfirmasi APK 606. Belum uji dengar atau koneksi dua HP dengan build baru.

- Stabilitas — tes audit desktop dan logika tiga putaran, jendela Windows dengan dua kartu offline non-Stereo, go test -count=1 ./... dan go vet ./... lulus. ThreadSanitizer Windows gagal mengalokasikan memori sebelum tes -race dimulai (error 87), termasuk percobaan ulang dengan alamat dasar linker eksplisit.

- Audit logika — go test -count=1 ./... baseline lulus. Overlay TestLogic tiga kali menghasilkan 12 kegagalan konsisten dan satu kontrol lulus per putaran. go vet overlay dan git apply --check lulus. Tanpa uji fisik.

- Audit v0.6.6 — npm run verify baseline lulus. Tes tambahan gagal pada loop Watch, status sesudah disconnect, tulis saat membuka tab dan rollback kanal. Overlay lulus delapan kombinasi kanal/host, go test ./... dengan overlay, tes audit dua kali, go vet desktop dan git apply --check. Belum uji native dengan dua HP.

- Review v0.6.3 lokal — npm run verify, go vet ./..., TestPreview dengan SORYVU_PREVIEW=1, TestDefaultLandingPageAndSidebar dan build MyGo Windows serta Android debug lulus (versi masih 0.6.2). TestPreview semula gagal karena Host LAN menjadi halaman awal. Tes -race untuk internal/lan dan internal/update terhambat ThreadSanitizer Windows error 87 saat alokasi memori, termasuk uji serial. Linker internal tidak mendukung runtime/race. Belum uji fisik atau migrasi installer.

- Aset — go run ./tools/assets, pratinjau 54 ikon MyGo, XML galeri dan 70 entri ZIP diperiksa. Build MyGo Windows dan Android debug lulus. npm run verify dan go vet ./... lulus setelah kunci Gradle dilepas. Belum diuji di perangkat fisik.

- Uji fisik Auto Calibration v0.6.0 (`XFW-M18`, 2 HP Android, `Microphone (Realtek(R) Audio)`) — putaran 1 gagal (`0/5` pulsa PC) karena `TurnMS 450 ms` lebih pendek dari `SharedLead 160 ms + XFW-M18 ~324 ms + chirp 40 ms`. Setelah `TurnMS` dinaikkan ke `750 ms` (`GuardMS 250 ms`), kalibrasi berhasil akurat `< 1 ms`: PC (`XFW-M18`) `-80 ms` (`Uji +0.0 ms`), HP 1 `Awal -228.3 ms` → `+148 ms` (`Uji +0.4 ms`), HP 2 `Awal -219.7 ms` → `+140 ms` (`Uji +0.9 ms`). Di `PC -80 ms` terdengar *bredet-bredet* (headroom tinggal ~5 ms sebelum clamp `at`); jernih di `-75 ms` dan `0 ms`. Batas bawah solver otomatis PC diamankan ke **`-50 ms`** (~30 ms margin jitter). Label `localhost` di Android diperbaiki via `getprop ro.product.model` + fallback IP di desktop.

- Rencana v0.6.0 — git check-ignore mengonfirmasi dokumen lokal. npm run verify lulus setelah dua alat ukur sementara dengan fungsi main terpisah dipindahkan ke build/_audio_probes/. Belum ada implementasi kalibrasi otomatis.

- Uji kelima Realtek 14,90 detik tanpa berkas audio. Puncak berulang di 610,4–611,9 ms pada 13 pulsa. Puncak agregat 610,9 dan 618,9 ms, jarak 8 ms tanpa atribusi perangkat. Pola 60,8 ms tak terlihat lagi. Asumsi PC −80 dan HP +148 ms belum dikonfirmasi. Tunggu uji dengar.

- Uji keempat Realtek 14,91 detik tanpa berkas audio. Puncak agregat 596,4 dan 657,2 ms, jarak 60,8 ms. Jika PC −60 dan HP +108 ms, perubahan +20,5 ms mendukung PC terlambat. Uji berikutnya PC −80 dan kedua HP +148 ms. Belum terukur per HP.

- Uji ketiga, PC −80 ms dan kedua HP +108 ms menurut pengguna. Realtek 14,91 detik, 13 pulsa, tanpa berkas audio. Dua puncak agregat 589,8 dan 630,1 ms (selisih 40,3 ms), terlihat bersama pada pulsa 1, 12 dan 13. Belum diketahui perangkat mana yang lebih awal. Uji pembeda dengan hanya mengubah koreksi PC menjadi −60 ms.

- Uji kedua, PC 0%, dua HP aktif, 14,91 detik tanpa berkas audio. Puncak dominan sekitar 497 ms, puncak lemah sekitar 514 ms. Jarak 188 ms hilang, mendukung dugaan PC terlambat. Selisih 17 ms belum teratribusi. Konfirmasi trim awal sebelum uji kompensasi.

- Uji akustik Realtek melalui CABLE Input, keluaran Windows XFW-M18. Sampel 14,88 detik di memori, tanpa berkas audio. Dua puncak berulang berselisih sekitar 188 ms pada 12 dari 13 pulsa. Perlu isolasi monitor PC sebelum menetapkan koreksi.

- Koreksi dua arah — TestAdvanceOnlyLocalMonitor dan TestLiveMonitorChangeDuringPlayback lulus 20 kali, npm run verify, go vet ./... dan go tool mygo build lulus. EXE responsif. Selisih akustik belum diukur.

- Perubahan 0 → 80 → 0 ms hampir tidak terasa menurut pengguna. TestLiveMonitorChangeDuringPlayback lulus 20 kali (pergeseran 8 blok di timeline), npm run verify dan go vet ./... lulus. Isolasi keluaran PC lewat Volume pemutar untuk memeriksa kemungkinan jalur langsung.

- Build uji monitor PC — npm run verify, go vet ./..., tes jeda dan kanal lima kali serta go tool mygo build -o build/trim-test lulus. EXE terbuka dan responsif. Validasi akustik menunggu uji pengguna.

- Kandidat v0.5.5 — npm run verify, kit:check:strict, go test -race -count=1 ./internal/lan, build distribusi lokal Windows x64 dan Android ARM64, SHA-256, Ed25519, apksigner dan aapt2 lulus. ADB install -r berhasil pada I2216 (505), EXE baru responsif. AudioFlinger menunjukkan 48 kHz, nol underrun pada lima sampel dan latensi track 101,08 ms. APK yang sama dipasang dan dibuka di Redmi Note 5 (Android 10). AudioFlinger mengonfirmasi kedua track aktif 48 kHz bersamaan dengan 4 koneksi TCP. Sampel Redmi menunjukkan latensi track 154–157 ms, nol underrun. Beda waktu akustik belum diukur.

- Review ulang #8 (c572731) — ekspor bersih lulus gofmt, go test -count=1 ./... dan go vet ./.... Mutasi +40 pada helper terdeteksi 484 vs 480. Saat review ada duplikasi helper di perubahan lokal playback.go di luar PR. Duplikasi dibersihkan sebelum build lokal.

- PR #8 — go test -count=1 ./..., go vet ./..., go test -race -count=1 ./internal/lan lulus. Uji overlay mixer Windows 10,5 detik per target menghasilkan nol frame mixer terlambat dan koreksi 121/954 (110 ms) serta 0/953 (160 ms). Tes heartbeat gagal pada receiver lama dan lulus 5 kali pada PR. gofmt -l menandai internal/lan/sync_test.go.

- Perbaikan Issue #7 (`fix/audio-sync-heartbeat-v0.5.5`) — `go test -v -count=1 -run "TestFollowWithoutDoubleLookaheadStaysNeutral|TestStreamHeartbeatDoesNotBlockFrames|TestClockSlew|TestWarmupClockCollectsSamples" ./internal/lan` dan `go vet ./...` lulus.

- Pemeriksaan ulang v0.5.4 — ADB AudioFlinger saat Siarkan sistem aktif dan go test -overlay TestMixerQuality dengan mixer Windows. Koreksi 484 ke 480 menetap di Windows. Uji pembanding sementara mengurangi koreksi dan menghilangkan keterlambatan mixer pada sampel uji. Lanjutkan dengan verifikasi sinkronisasi akustik sebelum perubahan produksi. Rincian lokal di docs/AUDIO-QUALITY.md.

- Audit kualitas suara — go test -overlay dengan TestQualityProbe dan go test -count=1 ./internal/lan ./internal/audio ./cmd/calibrate lulus. Probe sintetis menunjukkan atenuasi treble saat koreksi dan celah saat blok hilang. ADB kosong. Tidak ada perubahan aplikasi.

- `v0.5.4` publik — [GitHub Releases v0.5.4](https://github.com/Kyuzan0/Soryvu/releases/tag/v0.5.4), commit `f208a50`. Kedua installer/APK ditandatangani dengan kunci distribusi permanen + Ed25519 `.sig`; unduhan anonim HTTP 200 OK.
- `npm run verify` (32/32 tes ProjectKit, 7/7 paket Go, `go vet`, `kit:docs`, `kit:ci`) dan `npm run kit:check:strict` lulus.
- `npm run kit:docs` dan `npm run kit:check` diverifikasi setelah pembaruan dokumentasi dan `LICENSE`.

## Langkah berikutnya

- Uji build stabilitas di PC dan dua HP dengan kanal non-Stereo, putus-sambung, pergantian mode, pembatalan kalibrasi dan Pulihkan. Ulangi race detector pada lingkungan kompatibel.

- Uji fisik `Siarkan sistem` dan `Sinkron PC + HP` pada `v0.5.4` (Desktop + Android), lalu catat hasil `calibrate.exe` bila tersedia.
