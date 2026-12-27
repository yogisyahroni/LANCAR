# BUG-CHAT-MASK-BYPASS — penyamaran kontak chat bisa dilewati, dan merusak teks biasa

**Status:** DITUTUP. Pola pengenal nomor diperbaiki; lima test regresi menjaga kedua arah.
**Ditemukan:** 2026-12-27, saat memetakan permukaan penyamaran kontak lintas pihak (P0 PII).
**Klasifikasi:** PII (`[REVIEW:pii]`).

## Masalahnya

`maskContactDetails` (`order-service/internal/service/chat_service.go:121`) dipakai untuk menyamarkan
kontak di isi chat dan di deskripsi laporan barang hilang (`ride_lost_item.go:84`). Pola lamanya:

```go
var phoneLike = regexp.MustCompile(`(?i)(?:\+?62|0)\d[\d\s-]{7,14}`)
```

Dua cacat, dan keduanya berlawanan arah:

1. **Nomor lolos.** Kelas karakter hanya menerima digit, spasi, dan tanda hubung — tidak titik atau
   tanda kurung — dan `\d` diwajibkan **langsung** setelah `62`, sehingga satu spasi saja sudah
   membuat seluruh nomor tidak dikenali.
2. **Teks biasa dirusak.** Karena satu `0` di mana pun cukup untuk memulai pencocokan, rangkaian
   yang bukan nomor ikut tercabik.

Test lama tidak menangkap keduanya: `TestMaskContactDetails` hanya memeriksa bahwa keluaran
**berubah**, jadi nomor yang lolos sebagian tetap hijau.

## Bukti merah sebelum perbaikan

Test baru di `internal/service/chat_mask_test.go` menuntut hasil akhirnya — tidak boleh ada satu pun
rangkaian angka ≥4 digit yang tersisa:

```
--- FAIL: TestMaskContactDetailsClosesSeparatedPhoneFormats/titik
    chat_mask_test.go:62: tidak ada penanda penyamaran:
    "transfer ke 0812.3456.7890 ya" -> "transfer ke 0812.3456.7890 ya"
--- FAIL: .../kurung
    "nomor saya (0812) 3456-7890" -> "nomor saya (0812) 3456-7890"
--- FAIL: .../plus62_berspasi
    "wa saya +62 812-3456-7890" -> "wa saya +62 812-3456-7890"
--- FAIL: .../plus62_berspasi_titik
    "hub +62 812.3456.7890" -> "hub +62 812.3456.7890"
--- FAIL: TestMaskContactDetailsLeavesOrdinaryTextAlone
    chat_mask_test.go:82: teks biasa ikut disamarkan:
    "order 2026-12-27 sudah selesai" -> "order 2[kontak disamarkan]sudah selesai"
```

Kegagalan terakhir itulah yang tidak saya duga: nomor telepon bukan satu-satunya yang terdampak.

## Perbaikannya

```go
var phoneLike = regexp.MustCompile(`(?i)(?:\+62|62|0)[\s.()-]*\d(?:[\s.()-]*\d){7,13}`)
```

Tiga perubahan yang disengaja:

- Pemisah boleh titik dan tanda kurung, bukan hanya spasi dan hubung.
- Tidak ada lagi `\d` wajib tepat setelah awalan, sehingga `+62 812…` dikenali.
- Jumlah digit dibatasi 8–14 (`\d` pertama + 7..13), cukup untuk nomor Indonesia dan terlalu pendek
  untuk menelan tanggal atau nominal.

## Bukti hijau dan uji mutasi

```
ok  tembus/order-service/internal/service
go build ./...  exit 0      go vet ./internal/...  exit 0
go test ./...   seluruh paket order-service ok
```

Uji mutasi (AGENTS.md §15.8) — pola lama dikembalikan, kelima test harus merah:

```
mutation applied (old permissive pattern restored)
--- FAIL: TestMaskContactDetailsClosesSeparatedPhoneFormats/titik
--- FAIL: TestMaskContactDetailsClosesSeparatedPhoneFormats/kurung
--- FAIL: TestMaskContactDetailsClosesSeparatedPhoneFormats/plus62_berspasi
--- FAIL: TestMaskContactDetailsClosesSeparatedPhoneFormats/plus62_berspasi_titik
--- FAIL: TestMaskContactDetailsLeavesOrdinaryTextAlone
--- pulih ---  ok
```

Percobaan mutasi **pertama gagal membuktikan apa pun**: skripnya mencari pola lama untuk memastikan
target ada, padahal berkas sudah berisi pola baru, sehingga berakhir `MUTATION_TARGET_MISSING` tanpa
pernah mengubah apa pun. Percobaan kedua memakai target yang benar.

## Yang tidak diklaim

- **Tiga service lain: sudah diperiksa, dan tidak menderita cacat yang sama.** Ini koreksi terhadap
  versi awal dokumen ini yang menyebut "belum diperiksa":

  | Util | Sifat | Hasil |
  |---|---|---|
  | `merchant-service/internal/util/mask_phone.go:26` | menyamarkan **seluruh nilai field** (digit diekstrak, 4 awal + 2 akhir) | `"+62 812-3456-7890"` → `"0812-XXXX-XX90"`; idempoten |
  | `admin-service/src/controllers/order/_shared.ts:304` | menyamarkan **seluruh nilai field** (setiap digit ber-≥4 digit di belakangnya) | `"081234567890"` → `"********7890"`; pemisah dibuang |
  | `auth-service/internal/service/otp_utils.go:79` | menyamarkan **seluruh nilai field** (prefix + bintang + 4 akhir) | `"+6281234567890"` → `"+62****4567890"` |

  Ketiganya menerima satu nilai utuh, bukan teks bebas, sehingga tidak punya masalah pemindai yang
  dialami `order-service` (yang harus menemukan nomor **di dalam** kalimat). Perilaku admin-service
  dikunci test baru `admin-service/src/controllers/order/maskPhone.test.ts` (4 test hijau).
  Dua lainnya belum punya test pengunci — dicatat sebagai sisa risiko, bukan sebagai klaim aman.
- **Belum ada test end-to-end** yang mengirim chat berisi nomor lalu membacanya kembali dari API;
  yang dibuktikan adalah fungsi penyamarannya.
- **Penyamaran hanya di teks.** Nomor pada field terstruktur (mis. `recipient_phone` di response
  pesanan) disamarkan di tempat lain dan tidak dicakup perubahan ini.
