# Versioning dan GitHub Release

[CHANGELOG.md](../CHANGELOG.md) menentukan versi. ProjectKit menyinkronkan package.json, mygo.json, mobile/mygo.json dan internal/update/version.json. Nilai terakhir disertakan dalam kedua aplikasi. Hindari flag versi manual saat build.

## Menyiapkan versi

1. Tulis perubahan di Unreleased. Jalankan npm run release:prepare -- minor --dry-run lalu hilangkan --dry-run setelah meninjau perubahan. Gunakan patch untuk perbaikan dan major untuk perubahan besar.
2. Gunakan tiga angka stabil. MyGo menghitung versionCode Android sebagai major x 10000 + minor x 100 + patch. Minor dan patch dibatasi sampai 99. Setelah 0.2.0 dengan kode 200, 0.3.0 menghasilkan 300. Naikkan versi untuk setiap distribusi yang berbeda.
3. Jalankan npm run verify dan npm run build:local di Windows dengan PowerShell 7, Go sesuai go.mod, Node 22, JDK 17, Android SDK 36, build-tools 36.0.0 dan NDK 28.2.13676358. Installer, APK debug dan SHA256SUMS.txt ada di build/local/v<versi>/assets. Commit versi bersama changelog. Hook opsional npm run hooks:install mengikuti [aturan commit](../CONTRIBUTING.md). Jangan melakukan bump kedua untuk versi yang sama.

## Build dan distribusi

Workflow Soryvu release dijalankan manual dari main. Push dan tag tidak memublikasikan rilis. Tanpa opsi draft, hasilnya hanya artefak pengujian Actions. Dengan opsi draft, workflow memeriksa versi, menjalankan tes, membuat paket dan menyiapkan draft GitHub Release v<versi> pada commit yang diuji. Publikasi perlu tindakan terpisah dari pengelola. Periksa commit, catatan, checksum dan instalasi kedua platform sebelum menerbitkan. Pertahankan nama aset yang dihasilkan.

Siapkan Secrets Actions ANDROID_KEYSTORE_BASE64, ANDROID_KEY_ALIAS, ANDROID_KEYSTORE_PASSWORD dan ANDROID_KEY_PASSWORD jika kata sandi kunci berbeda. Cadangkan keystore di luar repositori. Build distribusi harus menggunakan kunci yang sama di setiap versi. APK debug dan distribusi dapat berbeda tanda tangan sehingga tidak bisa dipasang saling menimpa. Cadangkan data sebelum menghapus instalasi lama. Installer Windows belum menggunakan Authenticode.

## Pembaruan aplikasi

Cek update meminta metadata [rilis stabil terbaru](https://docs.github.com/en/rest/releases/releases#get-the-latest-release) saat tombol ditekan. GitHub menerima permintaan HTTPS tanpa token. Tidak ada proxy pribadi, pengiriman audio, penggantian executable atau penghentian sesi. Aplikasi hanya menawarkan versi lebih tinggi dengan aset platform yang sesuai. Peramban mengunduh dari Kyuzan0/Soryvu. Verifikasi SHA-256 unduhan dengan Get-FileHash dan SHA256SUMS.txt sebelum instalasi. Checksum mendeteksi kesalahan transfer, bukan bukti identitas penerbit.

Bila ada regresi, siapkan versi perbaikan dengan nomor lebih tinggi dan kunci yang sama. Jangan menimpa paket lama. Pengaturan generik release.enabled ProjectKit tetap nonaktif. Workflow Soryvu melakukan build native sendiri.
