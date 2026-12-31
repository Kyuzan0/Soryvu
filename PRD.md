# PRD — Soryvu

Baseline v0.5.4 · 31 Desember 2026 · [Desain](DESIGN.md)

## Tujuan

Pengguna yang punya beberapa perangkat dapat memakai speaker masing-masing untuk memainkan sumber audio yang sama. Pengguna memilih satu host, mengizinkan perangkat lain bergabung, lalu mengatur pemutaran dari host.

## Keputusan yang sudah dibuat

- Core memakai Go 1.27.5 dan aplikasi desktop (Windows x64) serta mobile (Android ARM64) memakai framework [MyGo](https://github.com/egoist/mygo) dengan UI native melalui paket `ui` bergaya **WinUI 3 Fluent Dark**.
- Perangkat dapat memakai Wi-Fi, Ethernet, tethering USB/Bluetooth PAN pada jaringan lokal yang sama (atau USB loopback via `adb reverse`). Komunikasi langsung memakai TLS 1.3 dengan verifikasi sidik jari SHA-256.
- Distribusi resmi diterbitkan lewat [GitHub Releases](https://github.com/Kyuzan0/Soryvu/releases) dengan verifikasi tanda tangan Ed25519 dan pembaruan dalam aplikasi.
- Lisensi proyek menggunakan [MIT](LICENSE).

## Kebutuhan fungsional

Dua komputer Windows, satu sebagai host sekaligus speaker lokal dan satu sebagai penerima. Gunakan berkas WAV pendek sebagai sumber uji yang dapat diulang. Pilihan ini mengisolasi masalah sinkronisasi sebelum menangani penangkapan audio sistem. Platform dan sumber audio produk akhir masih terbuka.

| ID | Kebutuhan | Cara menerima hasil |
| --- | --- | --- |
| P1 | Membentuk sesi lokal | Penerima bisa terhubung lewat alamat host tanpa internet. Permintaan yang ditolak tidak menerima audio. |
| P2 | Memutar bersama | Kedua perangkat memutar audio yang sama. Perintah jeda, lanjut, dan berhenti berlaku di keduanya. Volume lokal tetap independen. |
| P3 | Menjaga keselarasan | Rekam keluaran fisik kedua speaker selama 10 menit. Usulan awal selisih absolut persentil ke-95 maksimal 20 ms. Catat juga nilai terburuk dan perubahan selisih dari awal hingga akhir. |
| P4 | Menangani gangguan | Penerima yang bergabung terlambat atau tersambung kembali mengikuti posisi terkini. Host tetap berbunyi saat penerima putus. |
| P5 | Memperluas konektivitas | Setiap jalur tambahan diuji terhadap P2–P4 dan diberi keterangan batasan platform. |

## Metrik keberhasilan

Ambang P3 adalah target eksperimen yang perlu disepakati. Latensi dari sumber ke speaker diukur terpisah. Untuk film dan game, kebutuhan latensi itu perlu ditentukan sebelum memilih ukuran buffer.

## Keputusan berikutnya

1. Tentukan kontrol utama untuk jendela native pertama dan perilaku saat diminimalkan.
2. Tentukan pasangan perangkat pertama. Jika ponsel wajib sejak awal, uji penerima ponsel sebelum mengembangkan antarmuka desktop lengkap.
3. Pilih prioritas audio sistem atau pemutar berkas. Tentukan apakah host ikut bersuara secara default.
4. Tentukan arti koneksi kabel (USB langsung, jaringan USB, atau audio analog) dan peran Bluetooth (antarperangkat atau keluaran lokal).
