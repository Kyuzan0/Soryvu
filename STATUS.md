# Status — Soryvu

31 Desember 2026 · Rilis publik `v0.5.4` (Windows x64 & Android ARM64)

## Rencana

**Berjalan · Issue #7 (PR siap di `fix/audio-sync-heartbeat-v0.5.5`)** — Menghapus double-counting `+40 ms` pada `t.follow()` di `internal/lan/playback.go` dan memisahkan loop heartbeat HTTP `500 ms` di `internal/lan/receiver.go` ke goroutine terpisah (`clockShift`/`lastData` atomik). Menunggu review/merge PR dan uji dengar di Android 15 (`I2216`).

**Selesai · Audit kualitas suara v0.5.4** — Laporan lokal di docs/AUDIO-QUALITY.md. Pengukuran akustik nyata masih terbuka.

**Selesai · v0.5.4** — Perbaikan sinkronisasi audio mode `Siarkan sistem` (Issue #5, PR #6): target global tetap `+55 ms` tanpa drift `reserve` per perangkat, referensi `t.follow()` selaras `+40 ms`, pembulatan `math.Round(clock.offset)`, warmup jam 5 probe, dan heartbeat `500 ms`.

**Selesai · v0.5.3** — Modal pembaruan in-app (`ui.Dialog`), `InfoBar` inline berbasis severity, dan fallback redirect publik `releases/latest` saat `api.github.com` terkena rate-limit `403`/`429`.

**Selesai · v0.5.2** — Auto-disconnect klien native & browser saat host mati (12 detik) atau restart (sidik jari TLS berubah), status visual `Reconnecting` (kuning), pengosongan `h.ring[0]`, guard `interpolate()`, pengamanan `server.js`/`index.html`, dan tombol **Salin tautan host** di mobile (Issue #3, PR #4).

**Selesai · v0.5.1** — Perbaikan hasil audit codebase (Issue #1, PR #2): error spesifik updater + `os.MkdirAll`, validasi `Host.File()`, batas pending `/join` per IP, `sync.Once` di `Mirror.Stop()`, cleanup ticker desktop & beacon, deteksi dinamis Android `build-tools`, dan `powershell` di `build:local`.

**Selesai · v0.5.0** — Aset visual (`resources/icon.png`, 34 ikon UI, 4 ikon tray, banner, social preview), system tray dinamis, serta redesign UI WinUI 3 Fluent Dark (Desktop & Mobile).

**Selesai · Dokumentasi & Lisensi** — Penyelarasan `LICENSE` (MIT · Copyright 2026 Kyuzan0), `README.md`, `README.id.md`, `PRD.md`, `DESIGN.md`, `CONTRIBUTING.md`, `STATUS.md`, `docs/TECH-STACK.md`, dan `docs/VERSIONING.md`.

## Progres

- **Validasi fisik lintas perangkat** masih terbuka: pengukuran akustik 10 menit dengan `calibrate.exe`, pemutaran layar terkunci Android 30 menit, USB ADB, dan Bluetooth PAN.
- **Implementasi S01–S10 & M01–M05** sudah tersedia pada rilis publik `v0.5.4` (iOS dikecualikan dari rencana).

## Kendala

- Pengujian otomatis `go test -race ./...` di host Windows ini terkendala inisialisasi ThreadSanitizer (`error code: 87`).
- Pengukuran fisik 2 perangkat nyata tetap memerlukan perangkat Android fisik & perekam stereo.

## Verifikasi

- Perbaikan Issue #7 (`fix/audio-sync-heartbeat-v0.5.5`) — `go test -v -count=1 -run "TestFollowWithoutDoubleLookaheadStaysNeutral|TestStreamHeartbeatDoesNotBlockFrames|TestClockSlew|TestWarmupClockCollectsSamples" ./internal/lan` dan `go vet ./...` lulus.

- Pemeriksaan ulang v0.5.4 — ADB AudioFlinger saat Siarkan sistem aktif dan go test -overlay TestMixerQuality dengan mixer Windows. Koreksi 484 ke 480 menetap di Windows. Uji pembanding sementara mengurangi koreksi dan menghilangkan keterlambatan mixer pada sampel uji. Lanjutkan dengan verifikasi sinkronisasi akustik sebelum perubahan produksi. Rincian lokal di docs/AUDIO-QUALITY.md.

- Audit kualitas suara — go test -overlay dengan TestQualityProbe dan go test -count=1 ./internal/lan ./internal/audio ./cmd/calibrate lulus. Probe sintetis menunjukkan atenuasi treble saat koreksi dan celah saat blok hilang. ADB kosong. Tidak ada perubahan aplikasi.

- `v0.5.4` publik — [GitHub Releases v0.5.4](https://github.com/Kyuzan0/Soryvu/releases/tag/v0.5.4), commit `f208a50`. Kedua installer/APK ditandatangani dengan kunci distribusi permanen + Ed25519 `.sig`; unduhan anonim HTTP 200 OK.
- `npm run verify` (32/32 tes ProjectKit, 7/7 paket Go, `go vet`, `kit:docs`, `kit:ci`) dan `npm run kit:check:strict` lulus.
- `npm run kit:docs` dan `npm run kit:check` diverifikasi setelah pembaruan dokumentasi dan `LICENSE`.

## Langkah berikutnya

- Uji fisik `Siarkan sistem` dan `Sinkron PC + HP` pada `v0.5.4` (Desktop + Android), lalu catat hasil `calibrate.exe` bila tersedia.
