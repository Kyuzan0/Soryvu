# Keputusan teknologi

Windows x64 memakai Go 1.27.5 dan MyGo v1.0.0-beta.19. UI native berada di main.go agar MyGo dapat membangun paket root. internal/audio memvalidasi WAV dan memakai github.com/egoist/mygo/audio untuk playback WASAPI. Berkas dibaca ke RAM. Pulsa kalibrasi dibuat di memori. Tidak ada layanan cloud atau basis data.

Profil Projectkit go memakai Node.js 22 dan npm untuk verifikasi. Prototipe browser dipertahankan terpisah. Distribusi publik dan deploy nonaktif.

Streaming HTTPS memakai net/http Go dan Web Audio pada ponsel. Desktop memakai MyGo audio dan plugin audiocapture. Jalur WAV tambahan memanggil WinMM lewat golang.org/x/sys/windows. CLI kalibrasi dibangun dengan go build -o build/windows-amd64/calibrate.exe ./cmd/calibrate.
