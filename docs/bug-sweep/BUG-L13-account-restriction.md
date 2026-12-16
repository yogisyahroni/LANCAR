# BUG-L13 — penalti dan pembatasan akun SOS palsu ditelan tanpa jejak

Status: **FIXED untuk penelanan error** (1 akar masalah, 3 test). Celah L13 yang lain tetap terbuka,
lihat §Yang tetap terbuka.

Ditemukan saat menelusuri L13 (pembatasan akun wajib disertai alasan tertulis dan jalur keberatan).
Sapuan `_ =` saya pada ronde sebelumnya **melewatkan** lokasi ini karena pola regex-nya hanya
menyebut beberapa nama method (`Exec`, `Update`, `Create`, …) dan tidak mencakup `SuspendCourier`
atau `TerminateCourier`.

## Akar masalah

`backend/order-service/internal/service/sos_service.go`, di `executeResolution`:

```go
if count == 2 {
    slog.WarnContext(ctx, "Courier suspended due to 2nd fake SOS", ...)
    _ = s.sosRepo.SuspendCourier(ctx, incident.VictimCourierID, 3*24*time.Hour)
} else if count >= 3 {
    slog.WarnContext(ctx, "Courier terminated due to 3 or more fake SOS", ...)
    _ = s.sosRepo.TerminateCourier(ctx, incident.VictimCourierID)
}
```

Empat lokasi menelan error, semuanya pada konsekuensi yang menentukan apakah pengemudi yang
menyalahgunakan SOS masih boleh mengambil order:

| Baris | Yang ditelan | Akibat bila gagal |
|---|---|---|
| 326 | `SuspendCourier` | SOS palsu kedua: pengemudi **tetap aktif** |
| 329 | `TerminateCourier` | SOS palsu ketiga: pengemudi **tetap aktif** |
| 336 | `SetPriorityMultiplier` (helper, jalur palsu) | hadiah tidak diberikan, tanpa jejak |
| 340 | `SetPriorityMultiplier` (helper, jalur nyata) | idem |

Dampaknya bukan sekadar catatan hilang: log tetap mencetak "Courier suspended due to 2nd fake SOS"
**padahal penangguhannya gagal disimpan**. Operator yang membaca log akan menyimpulkan tindakan sudah
diambil, sementara pengemudi masih bisa mengambil order. Itu lebih buruk daripada tidak ada log sama
sekali, karena ia memberi rasa aman yang salah.

## Perbaikan

Keempatnya kini memeriksa error dan mencatat kegagalan dengan konteks (courier, incident id, jumlah
SOS palsu, dan penyebabnya). Keputusan desain yang disengaja: **kegagalan penangguhan tidak
menggagalkan resolve insiden**. Insidennya sudah terjadi dan statusnya sudah tersimpan; menggagalkan
seluruh resolusi karena satu penulisan gagal akan membuat operator kehilangan catatan insiden yang
sah. Yang berubah: kegagalannya sekarang terlihat dan dapat ditindaklanjuti.

Tidak ada mekanisme baru — memakai `slog.ErrorContext` yang sudah dipakai di berkas yang sama.

## Bukti test

`internal/service/sos_resolution_visibility_test.go` (3 test, paket `service`):

```text
--- PASS: TestFakeSOSSecondOffenceLogsFailedSuspension
--- PASS: TestFakeSOSThirdOffenceLogsFailedTermination
--- PASS: TestFakeSOSSuccessfulSuspensionDoesNotLogFailure
ok  tembus/order-service/internal/service
```

Test ini tidak menguji "fungsi dipanggil", melainkan bahwa kegagalan penyimpanan **terlihat**:
`slog` default diganti handler yang menangkap log ke buffer, lalu `SuspendCourier` dipaksa
mengembalikan error. Kasus ketiga menutup arah sebaliknya — penangguhan yang **berhasil** tidak boleh
dilaporkan gagal, agar perbaikan tidak menjadi alarm palsu.

**Dibuktikan bisa gagal:** mengembalikan `SuspendCourier` ke `_ =` membuat
`TestFakeSOSSecondOffenceLogsFailedSuspension` merah, dan memulihkannya kembali hijau.

## Insiden dalam penulisan test

Test sempat panik dua kali, dan keduanya berasal dari **fixture saya**, bukan dari kode yang diuji:
`stubSosRepo` belum menyediakan `GetUserIDByCourierProfileID`, lalu `GetFCMTokensByUserIDs`, yang
dipanggil goroutine notifikasi di akhir `executeResolution`. Kedua method dilengkapi; setelah itu
tidak ada panik.

## Verifikasi

```text
grep '_ = ' internal/service/sos_service.go   -> kosong
go test ./internal/service -run FakeSOS       3/3 PASS
```

## Yang tetap terbuka, dan tidak diklaim

**Celah L13 yang sebenarnya masih terbuka.** L13 menuntut pembatasan akun disertai **kode alasan
tertutup**; yang ada saat ini `FailureReason`/alasan berupa teks bebas. Perbaikan ini hanya
memastikan bahwa pembatasan yang **gagal** tidak hilang — bukan bahwa alasannya terstruktur. Butir
L13 di `docs/decisions/LEGAL-RIDE-2026.md` **tetap "Sebagian"**.

Juga tidak diklaim: penalti uang (`deductFakeSosPenalty`) tetap berjalan di goroutine terpisah tanpa
pemeriksaan hasil, karena ia memanggil HTTP ke payment-service dan bukan tulisan database — di luar
pola yang diperbaiki di sini.
