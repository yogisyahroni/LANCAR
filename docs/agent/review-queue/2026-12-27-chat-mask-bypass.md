# [REVIEW:pii] Pola penyamaran kontak chat: nomor lolos, teks biasa dirusak

- **Tanggal:** 2026-12-27 (UTC)
- **Area:** A (order-service)
- **Klasifikasi review:** pii
- **Berkas yang berubah:**
  - `backend/order-service/internal/service/chat_service.go` (satu pola regexp)
  - `backend/order-service/internal/service/chat_mask_test.go` (baru)
  - `docs/bug-sweep/BUG-CHAT-MASK-BYPASS.md` (baru)

## Apa yang berubah

`maskContactDetails` dipakai untuk menyamarkan kontak di isi chat dan deskripsi laporan barang hilang.
Pola lamanya (`(?:\+?62|0)\d[\d\s-]{7,14}`) tidak mengenali pemisah titik/kurung dan mewajibkan digit
langsung setelah `62`, sehingga `0812.3456.7890`, `(0812) 3456-7890`, dan `+62 812-3456-7890` lolos
utuh. Di sisi lain pola itu terlalu longgar: `order 2026-12-27 sudah selesai` berubah menjadi
`order 2[kontak disamarkan]sudah selesai`.

Pola baru: `(?:\+62|62|0)[\s.()-]*\d(?:[\s.()-]*\d){7,13}`.

## Bukti yang dijalankan

Merah lebih dulu — lima kegagalan, termasuk teks biasa yang tercabik (kutipan lengkap di
`docs/bug-sweep/BUG-CHAT-MASK-BYPASS.md`). Sesudah perbaikan:

```
ok  tembus/order-service/internal/service
go build ./...  exit 0      go vet ./internal/...  exit 0
go test ./...   seluruh paket order-service ok
```

Uji mutasi (AGENTS.md §15.8): pola lama dikembalikan → kelima test merah bersamaan (empat format
bocor + kontrol teks biasa), lalu `ok` setelah dipulihkan. Percobaan **pertama** tidak membuktikan apa
pun (`MUTATION_TARGET_MISSING` karena skripnya mencari pola yang keliru) dan diulang dengan target
benar.

## Yang tidak diklaim

- Tiga service lain punya util penyamaran sendiri (merchant-service, admin-service, auth-service);
  perilakunya belum diperiksa dan bisa punya cacat sama.
- Tidak ada test end-to-end lewat API; yang dibuktikan adalah fungsi penyamarannya.
- Field terstruktur seperti `recipient_phone` tidak dicakup perubahan ini.
