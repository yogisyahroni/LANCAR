# BUG-SETTLE-IDEMP-001 — reference pencairan merchant berubah di setiap percobaan

Status: **FIXED** (1 akar masalah, 2 test regresi)

## Akar masalah

`backend/order-service/internal/service/merchant_settlement_disburse_service.go` membangun
reference pencairan seperti ini:

```go
disbRef := fmt.Sprintf("SETTLE-%s-%d", settlement.ID.String()[:8], time.Now().UnixMilli())
```

Komponen kedua adalah **waktu percobaan**, bukan identitas kewajiban. Akibatnya satu settlement
mengirim `ReferenceID` berbeda pada setiap pemanggilan.

Ini bukan detail kosmetik. Provider memakai `ReferenceID` sebagai identitas operasi. Tiga akibat
nyata:

1. **Percobaan ulang bisa membayar dua kali.** Bila percobaan pertama timeout (uang mungkin sudah
   bergerak, respons tidak sampai), percobaan berikutnya membawa referensi baru — provider
   membacanya sebagai pencairan baru untuk kewajiban yang sama.
2. **Pada kode lama, menambahkan retry akan memperburuk keadaan.** Item 2 goal meminta retry pada
   jalur settlement. Menambahkan retry **sebelum** memperbaiki identitas ini akan mengubah setiap
   gangguan jaringan menjadi pembayaran ganda. Karena itu urutannya penting: identitas dulu, retry
   kemudian.
3. **Rekonsiliasi tidak bisa mencocokkan.** `settlement.disbursement_ref` hanya menyimpan referensi
   milik percobaan terakhir, sementara provider bisa memegang referensi lain dari percobaan
   sebelumnya. Pencocokan pencairan dengan settlement menjadi mustahil justru pada kasus yang paling
   perlu diaudit.

Kelas cacatnya sama dengan bug refund (item 1 goal): identitas operasi uang harus berasal dari
**entitas yang dioperasikan**, bukan dari waktu percobaan.

## Perbaikan

```go
disbRef := "SETTLE-" + settlement.ID.String()
```

Turunan langsung dari ID settlement. Percobaan ulang mengirim identitas identik; dua settlement
berbeda tidak pernah bertabrakan karena ID berbeda.

## Bukti test — gagal sebelum, lulus sesudah

`internal/service/merchant_settlement_disburse_idempotency_test.go` menjalankan jalur nyata
`disburseToMerchant` terhadap gateway palsu (`httptest`) dan membaca `ReferenceID` yang benar-benar
dikirim. Bukan pembacaan kode, bukan pemanggilan fungsi pembantu.

**Sebelum perbaikan — gagal pada kasus yang tepat:**

```text
--- FAIL: TestDisbursementReferenceIsStableAcrossRetries (0.01s)
    reference_id berubah antar percobaan: "SETTLE-6c70184b-1797415374908"
    lalu "SETTLE-6c70184b-1797415374915" — retry akan dianggap pencairan baru
    oleh provider dan bisa membayar dua kali
--- PASS: TestDisbursementReferenceDiffersPerSettlement (0.00s)
```

**Sesudah perbaikan — keduanya lulus:**

```text
--- PASS: TestDisbursementReferenceIsStableAcrossRetries (0.01s)
--- PASS: TestDisbursementReferenceDiffersPerSettlement (0.00s)
ok  tembus/order-service/internal/service  0.177s
```

Kasus kedua sengaja ada: perbaikan yang salah arah — memakai konstanta global — akan membuat semua
settlement memakai referensi yang sama, dan pencairan kedua akan dianggap replay sehingga merchant
**tidak dibayar**. Test ini menutup kedua arah kesalahan sekaligus.

## Insiden dalam penulisan test, dan apa yang diperbaiki karenanya

Test pertama saya panik dengan `nil pointer dereference` di baris 218: goroutine notifikasi di akhir
`disburseToMerchant` memanggil `s.notificationSvc.Send` tanpa guard nil. Test tidak pernah sampai ke
perbandingan yang saya maksud, jadi kegagalannya tidak bermakna. Stub notifikasi ditambahkan agar
test menguji yang seharusnya.

Panik itu memperlihatkan hal lain: **`notificationSvc` bisa nil di jalur produksi** dan goroutine di
baris 215–230 tidak memeriksanya. Belum saya perbaiki di sini karena di luar lingkup identitas
pencairan, dan tercatat sebagai temuan terbuka di bawah.

## Verifikasi

```text
go build ./...                                   exit 0
go test ./internal/service -run TestDisbursementReference   2/2 PASS
go test ./internal/service -count=1                          ok 0.807s
tidak ada test yang bergantung pada format referensi lama    (grep kosong)
```

## Yang masih terbuka, dan tidak diklaim

1. **Retry pada pencairan belum ditambahkan.** Perbaikan ini membuat retry *aman*, tidak membuatnya
   *ada*. `client.Do` di baris 165 masih satu percobaan tanpa backoff.
2. **`notificationSvc` nil di jalur sukses** akan panik (baris 218). Ditemukan lewat test di atas,
   belum diperbaiki.
3. **Idempotensi di sisi provider belum diuji.** Saya berasumsi provider memperlakukan `ReferenceID`
   sebagai kunci idempotensi karena itu pola yang dipakai di seluruh repo ini (refund memakai refund
   ID, wallet memakai `GetTransactionByReferenceID`). Asumsi itu **UNVERIFIED** terhadap dokumentasi
   provider — tidak ada akses ke sana.
