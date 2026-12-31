# PRD — Soryvu

Draf diskusi, 31 Desember 2026 · [Desain](DESIGN.md) · [Backlog](docs/planning/BACKLOG.md) · [Tahap pertama](docs/planning/sprints/sprint-01.md)

## Tujuan

Pengguna yang punya beberapa perangkat dapat memakai speaker masing-masing untuk memainkan sumber audio yang sama. Pengguna memilih satu host, mengizinkan perangkat lain bergabung, lalu mengatur pemutaran dari host.

## Keputusan yang sudah dibuat

- Core memakai Go dan aplikasi desktop memakai framework [MyGo](https://github.com/egoist/mygo) dengan UI native melalui paket `ui`. Seluruh antarmuka desktop ditulis dalam Go.
- Perangkat dapat memakai Wi-Fi, Ethernet, atau kombinasi keduanya pada jaringan lokal yang sama. Komunikasi langsung antarperangkat harus diizinkan.
- Bluetooth dan kabel tetap masuk rencana. Jenis kabel selain Ethernet perlu diperjelas.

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
