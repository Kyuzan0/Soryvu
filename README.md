![Soryvu — Audio tersinkronisasi di jaringan lokal](assets/images/banner.svg)

# Soryvu

<p align="center">
  <a href="https://github.com/Kyuzan0/Soryvu/releases/download/v0.5.4/soryvu-setup-0.5.4-amd64.exe"><img src="assets/images/download-windows.svg" alt="Unduh Soryvu untuk Windows x64" width="232"></a>
  <a href="https://github.com/Kyuzan0/Soryvu/releases/download/v0.5.4/soryvu-mobile-0.5.4.apk"><img src="assets/images/download-android.svg" alt="Unduh Soryvu untuk Android ARM64" width="232"></a>
</p>

## Unduh

[Windows x64](https://github.com/Kyuzan0/Soryvu/releases/download/v0.5.4/soryvu-setup-0.5.4-amd64.exe) | [Android ARM64](https://github.com/Kyuzan0/Soryvu/releases/download/v0.5.4/soryvu-mobile-0.5.4.apk) | [Semua rilis](https://github.com/Kyuzan0/Soryvu/releases)

Pasang rilis publik pertama secara manual jika pernah memakai build uji, termasuk v0.4.0 lokal. APK debug memakai kunci lain. Cadangkan data sebelum mencopot APK debug.

## Pembaruan

Soryvu memeriksa [GitHub Releases](https://github.com/Kyuzan0/Soryvu/releases) 15 detik setelah dibuka dan setiap enam jam selama berjalan (dengan fallback redirect publik `releases/latest` bila kuota API GitHub dibatasi). Nonaktifkan **Cek update otomatis** di halaman **Pengaturan** untuk pemeriksaan manual saja. Saat versi baru tersedia, modal pembaruan in-app menampilkan perubahan versi, ukuran, dan catatan rilis. Pilih **Unduh**, **Nanti**, atau **Lewati versi**.

Sebelum memasang, hentikan pemutaran dan putuskan sesi LAN. Windows menawarkan menjalankan aplikasi kembali di akhir installer. Android memerlukan konfirmasi sistem dan mungkin meminta izin memasang aplikasi dari Soryvu. Build uji/debug memakai kunci berbeda dari rilis publik.

## Desktop Windows x64

Buka `build/windows-amd64/Soryvu.exe` (atau aset rilis di `build/release/v0.5.4/desktop/windows-amd64/Soryvu.exe`). Aplikasi Desktop memakai antarmuka **WinUI 3 Fluent Dark** (Windows 11 Mica, **Sidebar** 4 halaman: *Pemutar*, *Host LAN*, *Speaker LAN*, *Pengaturan*) serta **system tray dinamis** (*Siaga*, *Memutar*, *Host LAN*, *Speaker LAN*).

Klik **Audio uji** lalu **Putar / Jeda** untuk mendengar satu pulsa setiap detik selama 12 detik. Mulai dengan volume rendah. Gunakan **Pilih WAV** untuk PCM 16-bit, mono atau stereo, 8–192 kHz, maksimal 128 MiB. **Berhenti** mengembalikan posisi ke awal. Volume hanya berlaku untuk pemutar ini.

Build dari sumber dengan Go 1.27.5, Node.js 22+, dan MyGo v1.0.0-beta.19 menggunakan `npm run build:local` (PowerShell) atau `go tool mygo build`. Jalankan langsung dengan `go run .`. Setelah mengubah ikon SVG di `assets/app/` atau `assets/tray/`, jalankan `go run ./tools/assets`. Jalankan `npm run verify` untuk menguji proyek. Lihat [desain](DESIGN.md) dan [progres](STATUS.md).

## Menghubungkan speaker

Perbarui kedua perangkat. Android dan Windows menerima URL lengkap atau IP diikuti tanda # dan 24 digit heksadesimal yang ditampilkan host. Sidik jari adalah awalan SHA-256 sertifikat, berubah setiap host dimulai dan berlaku maksimal tujuh hari. Ambil langsung dari layar host. Untuk browser, cocokkan awalan SHA-256 lewat detail sertifikat sebelum menerima sertifikat lokal. Bila browser tidak memungkinkan verifikasi, gunakan aplikasi native. Jangan abaikan peringatan tanpa memeriksa.

**Discovery Android** nonaktif saat aplikasi dibuka. Pada PC atau Android yang menjadi host, mulai host lalu tekan **Tampilkan 60 dtk**. Tekan **Cari host** di HP penerima. Setelah tiga detik, cocokkan 24 karakter sidik jari dengan layar host dan pilih **Cocok, gabung**. Cocokkan kode sesi lalu izinkan di host. Tekan **Sembunyikan** untuk menghentikan pengumuman tanpa memutus audio. Daftar hasil adalah cuplikan, tekan Cari host lagi untuk memperbarui.

Pengumuman UDP lokal port 4319 hanya memuat penanda aplikasi dan sidik jari publik. Tidak ada audio atau kode sesi. Bila broadcast diblokir, gunakan alamat manual melalui TLS pada TCP 4318.

**Cari host DNS** di desktop mencoba layanan _soryvu._tcp.local atau nama soryvu.local dan soryvu melalui resolver sistem. Perlu alias atau rekaman DNS lokal. Sidik jari tetap diisi sendiri. Untuk pasangan stereo, pilih Kiri pada satu receiver dan Kanan pada lainnya.

Untuk USB dengan debugging Android yang sudah diotorisasi, pilih IP 127.0.0.1 di PC dan jalankan adb reverse tcp:4318 tcp:4318 dengan satu HP terhubung. Gunakan alamat loopback beserta sidik jari di HP. Setelah selesai jalankan adb reverse --remove tcp:4318. Bluetooth PAN dan tethering USB memakai IP adaptor privat seperti LAN.

Di Android tekan **Host WAV**, izinkan speaker setelah mencocokkan kode, lalu pilih WAV. Jeda menghentikan siaran hingga dilanjutkan. Uji dengan layar aktif dahulu.


1. Di Windows buka **Pemutar / LAN**. Pilih IP adaptor LAN dengan **Ganti IP**, lalu **Mulai host**. Gunakan hanya jaringan tepercaya. Server HTTPS port 4318 terikat pada satu alamat IPv4 privat. Aplikasi tidak mengubah firewall.
2. Buka URL yang tampil di browser ponsel lalu tekan **Aktifkan speaker**. Di komputer penerima, jalankan Soryvu, buka menu LAN, masukkan IP#sidik-jari, lalu tekan **Gabung**.
3. Cocokkan kode delapan karakter. Tekan **Izinkan** atau **Tolak** pada host. Kembali ke pemutar dan coba **Audio uji** lalu **Putar / Jeda**. Biarkan tab penerima aktif.
4. Atur volume masing-masing perangkat. Koreksi waktu berjalan otomatis di desktop dan browser. Biarkan slider di **0 ms**. Gunakan trim hanya jika masih ada selisih fisik, misalnya dari Bluetooth. Geser ke kiri bila speaker terlambat. Untuk menutup seluruh sesi tekan **Putuskan**. Koneksi yang hilang lebih dari 12 detik memerlukan persetujuan ulang.

### Speaker PC dan HP bersamaan

Pilih **Sinkron PC + HP** setelah mengizinkan HP. Mode ini memakai VB-Audio Virtual Cable. Biarkan speaker fisik menjadi keluaran default Windows dan biarkan Soryvu memakai keluaran tersebut.

1. Putar audio di aplikasi sumber, misalnya YouTube di browser PC.
2. Klik **Mixer Windows**. Di bagian aplikasi, pilih output **CABLE Input (VB-Audio Virtual Cable)** hanya untuk aplikasi sumber. Hindari CABLE In 16ch. Jangan arahkan Soryvu ke kabel virtual dan jangan aktifkan Listen to this device.
3. Periksa indikator **Sinyal masuk**. Buka ulang tab HP jika sebelumnya terhubung ke versi lama. Gunakan trim 0 ms dahulu.
4. Setelah selesai, kembalikan output aplikasi sumber ke **Default** agar tetap terdengar tanpa Soryvu. Klik **Hentikan siaran**.

PC dan HP mengikuti target pemutaran bersama 160 ms setelah awal blok. Ini menambah latensi terhadap video. Perbedaan latensi fisik seperti Bluetooth mungkin masih membutuhkan trim di HP. Jika HP lebih cepat, geser trim ke kanan.

### Mode cepat

Untuk seluruh keluaran default Windows tanpa mengganti rute, gunakan **Siarkan sistem**. Speaker PC tetap langsung berbunyi. Seluruh penerima native (Desktop/Android) dan browser memakai target global tetap (`+55 ms` di atas `DirectLead`) dengan warmup sinkronisasi jam 5 probe cepat tanpa drift buffer adaptif per perangkat. Selisih fisik antar speaker bergantung pada latensi DAC/perangkat masing-masing. Bila host mati atau dimulai ulang (sidik jari TLS berubah), klien otomatis terputus. Jangan membuka receiver di PC sumber untuk mode ini karena bisa menimbulkan gema.

**Bluetooth dan kabel** — Sambungkan speaker di Windows terlebih dahulu. Tombol **Mixer Windows** membuka pengaturan audio per aplikasi. Tekan **Speaker WAV +** berulang kali untuk memilih satu keluaran WAV tambahan selain speaker utama atau kembali ke Nonaktif. Hindari memilih speaker utama dua kali. Slider di sebelah nama perangkat mengatur volume salinan. Untuk ponsel, Ethernet, Wi-Fi, USB tethering dan Bluetooth PAN hanya dapat dipakai jika keduanya memiliki IP privat yang saling terjangkau. Belum ada protokol Bluetooth atau USB langsung antaraplikasi.

**Privasi** — TLS 1.3 wajib pada semua koneksi aplikasi. Jangan gunakan jaringan publik atau bagikan audio sensitif. Jika host tidak terjangkau, periksa apakah adaptor sudah benar, jaringan mengisolasi klien, atau firewall memblokir aplikasi.

## Kalibrasi

Buka PowerShell di folder yang berisi calibrate.exe. Pastikan tersedia ruang untuk WAV 115 MB dan rekaman hasil pengujian.

```powershell
.\calibrate.exe -generate pulsa.wav
.\calibrate.exe -measure rekaman.wav
```

Putar pulsa.wav dari host. Rekam dua speaker dengan satu perekam stereo selama 10 menit. Isolasi sumber dengan satu mikrofon dekat tiap speaker, host di kanal kiri dan penerima di kanan. Gunakan PCM 16-bit 48 kHz. Hindari kliping dan kebocoran antarkanal. Nilai positif berarti speaker kanan terlambat. Ambang percobaan p95 sebesar 20 ms berlaku untuk 600 pulsa lengkap. Ukuran ini hanya membandingkan dua keluaran. Mengukur latensi sumber memerlukan referensi waktu terpisah.

## Prototipe browser lama


Atur SORYVU_TLS_KEY dan SORYVU_TLS_CERT ke berkas PEM lokal yang sesuai. Jalankan node server.js dengan Node.js 22 lalu buka https://127.0.0.1:4317 di komputer host.
Aktifkan speaker, pilih berkas audio (maksimal 32 MB), dan bagikan tautan LAN di halaman host.
Setiap pendengar membuka tautan lalu mengaktifkan speaker. Tekan Putar di host.
Ulang dari awal mengembalikan posisi ke nol. Tekan Putar untuk mulai lagi.

Gunakan jaringan lokal tepercaya. TLS 1.3 wajib. Siapa pun dengan tautan dapat mengunduh audio.
Audio disimpan di memori server sampai diganti atau server berhenti. Mulai ulang untuk mengganti tautan.
Biarkan tab terbuka. Sinkronisasi awal menggunakan perkiraan selisih jam dan Web Audio.
Latensi keluaran dan pergeseran jam audio selama pemutaran belum dikoreksi.

Uji manual otomatis dengan Python Playwright dan Edge pada server terpisah di port 14317.
Atur SORYVU_PORT=14317 untuk proses Node pengujian lalu jalankan python test_lan.py.

## Lisensi

Proyek ini dirilis di bawah [Lisensi MIT](LICENSE).
