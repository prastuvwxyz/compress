# idcompress

Kompres foto kartu identitas (KTP, SIM, paspor) tanpa AI. Satu binary Go, tanpa cgo.

Semua langkahnya algoritma klasik yang deterministik: input yang sama selalu menghasilkan
output yang sama byte per byte. Tidak ada model, tidak ada upscaling, tidak ada "enhance".

## Yang dilakukan, berurutan

1. **Tegakkan foto** sesuai tag EXIF Orientation (foto HP sering tersimpan miring).
2. **Kecilkan** sampai sisi terpanjang ≤ `max_long_edge` dengan Catmull-Rom (bicubic).
   Foto yang sudah kecil tidak diperbesar.
3. **Cari quality JPEG tertinggi** di rentang `[min_quality, quality]` yang muat di
   `target_kb` (binary search). 1 KB = 1000 byte, sama seperti hitungan Finder di Mac.
4. Kalau `min_quality` pun belum muat, **kecilkan lagi 10 % per putaran**, tapi tidak
   pernah di bawah `min_long_edge`. Kalau tetap tidak muat, file tetap ditulis dengan
   ukuran terkecil yang diizinkan dan laporan menandai `target not met`. Teks yang
   terbaca lebih penting dari batas ukuran.
5. **Metadata dibuang** (EXIF, GPS, model HP). File output ditulis `0600`.

## Preset

| Preset | Sisi terpanjang | Lantai | Quality | Quality min | Batas | Untuk |
|---|---|---|---|---|---|---|
| `archive` | 2400 px | 2400 px | 92 | 92 | – | arsip, nyaris tanpa kehilangan |
| `standard` (default) | 1600 px | 1200 px | 85 | 70 | 500 KB | upload / KYC |
| `small` | 1200 px | 1000 px | 80 | 60 | 200 KB | form dengan batas lampiran ketat |

Dasar angkanya: kartu ID-1 berukuran 85,6 × 54 mm, jadi 1000 px di sisi panjang kartu
≈ 300 dpi, batas umum agar NIK dan tulisan kecil terbaca. Foto HP jarang terisi penuh
oleh kartu, karena itu batasnya lebih besar dari 1000 px.

## Pakai

```sh
make build                                   # → bin/idcompress
./bin/idcompress ktp.jpg                     # → ktp.min.jpg di sebelahnya, preset standard
./bin/idcompress -preset small -o out/ fotos/   # satu folder (rekursif), struktur dicerminkan di out/
./bin/idcompress -target-kb 150 -grayscale ktp.jpg
./bin/idcompress -config config.example.toml fotos/
./bin/idcompress -presets                    # tampilkan preset
```

Flag: `-preset`, `-config`, `-o`, `-workers`, `-force`, `-format`, `-max-long-edge`,
`-min-long-edge`, `-quality`, `-min-quality`, `-target-kb`, `-grayscale`.
Urutan prioritas: preset < file config < flag.

Input: JPEG, PNG, WebP, BMP, TIFF. **HEIC (default iPhone) belum didukung** karena butuh
cgo; ubah dulu dengan `sips -s format jpeg in.heic --out in.jpg` di Mac.

Pengaman: menolak output yang akan menimpa file input, tidak menimpa output yang sudah ada
tanpa `-force`, menolak gambar > 100 MP sebelum di-decode (decompression bomb).

Exit code: `0` semua berhasil · `1` ada file gagal · `2` argumen/config salah.

## Struktur

```
cmd/idcompress/              CLI: parse flag, baca file, panggil usecase, cetak laporan
internal/domain/             Settings (immutable), preset, FitWithin
internal/port/               interface Codec + Transformer
internal/usecase/            keputusan: ukuran mana, quality berapa
internal/adapter/imagecodec/ decode/encode stdlib, EXIF orientation, resize x/image
internal/adapter/config/     baca TOML
```

## Cek

```sh
make check   # gofmt, vet, golangci-lint, test -race, gosec, govulncheck
```
