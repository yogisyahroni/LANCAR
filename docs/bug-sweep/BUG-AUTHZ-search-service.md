# BUG-AUTHZ-search-service — peran admin dibandingkan case-sensitive

Status: **FIXED** (1 akar masalah, 4 test regresi)

Ditemukan saat menulis test regresi authz untuk search-service (AUTHZ-SWEEP item 1d). Test itu
ditulis untuk mengunci perilaku yang sudah ada; satu kasusnya gagal dan membuka cacat yang belum
diketahui — pola yang sama seperti temuan ads-service pada ronde sebelumnya.

## Akar masalah

`backend/search-service/internal/handler/http.go`:

```go
func adminOnly(w http.ResponseWriter, r *http.Request) bool {
	role := r.Header.Get("X-User-Role")
	if role != "ops_admin" && role != "super_admin" && role != "admin" {
		fail(w, http.StatusForbidden, "admin access required")
		return false
	}
	return true
}
```

Perbandingan dilakukan apa adanya, tanpa normalisasi. Empat rute admin — `/admin/search/synonyms`,
`/admin/search/merchandising`, `/admin/search/quality`, `/admin/search/rebuild` — bergantung pada
fungsi ini.

## Dampak

`X-User-Role` diisi oleh api-gateway dari klaim JWT. Bila nilainya tidak persis huruf kecil:

- operator sah **terkunci** dari seluruh permukaan admin search (`ADMIN`, `Super_Admin` → 403),
  sementara service lain menerimanya karena mereka menormalkan peran lebih dulu;
- akibatnya wewenang operator bergantung pada kapitalisasi header, bukan pada perannya — persis
  jenis ketidakcocokan antar-service yang sulit didiagnosis saat insiden, karena gejalanya
  "kadang bisa, kadang tidak" tergantung halaman admin mana yang dibuka.

Ini bukan eskalasi hak akses (peran salah tetap ditolak), melainkan **penolakan yang salah**
terhadap operator berwenang, plus inkonsistensi kontrak antar-service.

## Perbaikan

```go
role := strings.ToLower(strings.TrimSpace(r.Header.Get("X-User-Role")))
```

Normalisasi yang sama dengan `ads-service`. `TrimSpace` juga menutup nilai dengan spasi di tepi.
Daftar peran yang diizinkan **tidak** dilonggarkan — hanya bentuk nilainya yang dinormalkan.

## Bukti test — gagal sebelum, lulus sesudah

`internal/handler/authz_test.go`, empat test:

```text
# SEBELUM perbaikan
--- PASS: TestAdminOnlyRejectsNonAdminRoles
--- PASS: TestAdminOnlyAcceptsAdminRoles
--- FAIL: TestAdminOnlyToleratesRoleCapitalisation
    peran admin "ADMIN" (kapitalisasi berbeda) ditolak; service lain menormalkan
    peran sebelum membandingkan
--- PASS: TestAdminOnlyFailureMessageDoesNotLeakAllowedRoles

# SESUDAH perbaikan
--- PASS: (keempat test)
ok  tembus/search-service/internal/handler
```

Yang ditegakkan:

1. **Peran non-admin ditolak 403** — `customer`, `courier`, `merchant`, `ops`, kosong, `cs_agent`,
   `zone_manager`, dan nilai **mirip** yang bukan admin (`adminx`, `super_admin2`, `administrator`).
2. **Peran admin diterima** — termasuk dengan spasi di tepi, karena `TrimSpace` menormalkannya.
3. **Kapitalisasi tidak mengunci operator sah** — `ADMIN`, `Super_Admin`, `OPS_ADMIN`.
4. **Pesan penolakan tidak membocorkan** peran mana yang diizinkan.

Test ini terbukti bisa gagal: mengembalikan perbandingan ke bentuk case-sensitive membuat
`TestAdminOnlyToleratesRoleCapitalisation` merah, dan memulihkannya kembali hijau.

## Verifikasi

```text
go build ./...                     exit 0
go test ./internal/handler -run AdminOnly        4/4 PASS
go test ./... (search-service)     3 paket ok, 0 FAIL
```

## Catatan proses: angka di AUTHZ-SWEEP sempat salah dua kali

Sebelum merapikan dokumen, saya menghitung cakupan test authz dengan dua cara yang keduanya salah:

1. **"4 dari 11"** — hanya memeriksa service yang saya sentuh, bukan seluruhnya.
2. **"9 dari 11"** — berbasis kata kunci (`Forbidden`, `401`, `requireInternal`), dan ternyata
   empat di antaranya bukan test otorisasi: `merchant_authorization_matrix_test.go` memang authz,
   tetapi `base_middleware_test.go` menguji mutation-audit, dan `policy_test.go` di
   developer-platform menguji kredensial webhook.

Tabel di `AUTHZ-SWEEP.md` sekarang menyebut **nama test**, bukan jumlah kemunculan kata kunci, agar
pembaca dapat memverifikasi tanpa mempercayai hitungan saya. Hasilnya: 8 service punya test
otorisasi nyata, developer-platform berdekatan tetapi belum, routing-service tidak memerlukan dan
alasannya tertulis.
