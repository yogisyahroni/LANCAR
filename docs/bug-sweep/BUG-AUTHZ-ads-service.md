# BUG-AUTHZ-ads-service — UUID nol lolos sebagai identitas admin

Status: **FIXED** (1 akar masalah, 4 test regresi)

Ditemukan saat menulis test regresi authz untuk ads-service (AUTHZ-SWEEP item 1d) — bukan saat
membaca kode. Test itu saya tulis untuk mengunci perilaku yang **sudah** ada; satu kasusnya gagal
dan membuka cacat yang belum diketahui.

## Akar masalah

`backend/ads-service/internal/handler/ads_handler.go`:

```go
func actorID(r *http.Request) (string, error) {
	id := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if _, err := uuid.Parse(id); err != nil {
		return "", err
	}
	return id, nil
}
```

`uuid.Parse("00000000-0000-0000-0000-000000000000")` **berhasil** — UUID nol adalah UUID yang sah
secara sintaksis. Akibatnya identitas hantu itu lolos `actorID`, lolos `merchantActor`, dan lolos
`adminActor` selama header peran berisi salah satu peran admin.

## Dampak

`/api/v1/admin/ads/campaigns/{id}/billing-adjustment` menyentuh penagihan iklan, dan
`/campaigns/{id}/suspend`, `/moderation` mengubah keadaan kampanye. Semuanya mencatat `actor` dari
`adminActor`. Dengan UUID nol:

- baris audit dan attribusi kampanye tercatat atas identitas yang tidak ada, sehingga tindakan
  penagihan tidak dapat dipertanggungjawabkan ke operator mana pun;
- pada rute yang memakai actor sebagai kunci (mis. kepemilikan/kuota), semua pemanggil berbagi satu
  identitas yang sama.

Ini kelas cacat yang **sudah pernah diperbaiki di payment-service** (`S2-PS-01`: "financial
mutations on a ghost wallet with a zero UUID"). Ads-service tertinggal.

## Perbaikan

```go
parsed, err := uuid.Parse(id)
if err != nil {
	return "", err
}
if parsed == uuid.Nil {
	return "", errors.New("actor id must not be the zero UUID")
}
```

## Bukti test — gagal sebelum, lulus sesudah

`internal/handler/ads_authz_test.go`, empat test yang memanggil fungsi penjaga yang **benar-benar
dipakai handler** (bukan salinannya):

```text
# SEBELUM perbaikan
--- PASS: TestAdminActorRejectsNonAdminRoles
--- PASS: TestAdminActorAcceptsAdminRoles
--- FAIL: TestAdminActorRejectsInvalidIdentity
    ads_authz_test.go:83: uuid nol: identitas tidak sah diloloskan ke handler admin
--- PASS: TestAdminBillingRouteIsRegistered

# SESUDAH perbaikan
--- PASS: TestAdminActorRejectsNonAdminRoles
--- PASS: TestAdminActorAcceptsAdminRoles
--- PASS: TestAdminActorRejectsInvalidIdentity
--- PASS: TestAdminBillingRouteIsRegistered
ok  tembus/ads-service/internal/handler
```

Yang ditegakkan keempat test:

1. **Peran non-admin ditolak 403** — `customer`, `courier`, `merchant`, `ops`, kosong, `cs_agent`,
   `zone_manager`. Rute ini menyentuh penagihan, jadi peran dukungan pun tidak cukup.
2. **Peran admin diterima** — termasuk `SUPER_ADMIN` huruf besar, karena pemeriksaan memakai
   `ToLower`; perbaikan yang terlalu ketat akan mengunci operator sah.
3. **Identitas tak sah ditolak 401** — kosong, bukan UUID, dan UUID nol.
4. **Rute admin penagihan tetap terdaftar** — bila pendaftarannya dihapus, penjaga kehilangan sasaran
   dan test menunjuk berkas yang berubah.

## Verifikasi

```text
go build ./...                    exit 0
go test ./internal/handler -run AdminActor|AdminBillingRoute   4/4 PASS
go test ./... (ads-service)       3 paket ok, 0 FAIL
```

## Yang tetap terbuka

Rute admin ads lain (`/inventory`, `/audit`, `/debug`, `/policy/proposals`) mengandalkan penjaga yang
sama; test di atas mengunci perilaku penjaganya, bukan setiap rute satu per satu. Bila salah satu
rute ditambahkan tanpa memanggil `adminActor`, test ini **tidak** menangkapnya — kecuali rute
penagihan yang secara eksplisit diperiksa keberadaannya.
