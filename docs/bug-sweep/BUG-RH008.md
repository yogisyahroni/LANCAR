# BUG-RH008 — biaya tulis tabel shadow pada trafik puncak (terukur)

Status: **MEASURED** — angka ada, kaveatnya dinyatakan.

## Kenapa ini dikerjakan, bukan ditunda

Evidence RH-008 sebelumnya menyebut satu butir tersisa:

> pengukuran biaya tulis tabel shadow pada trafik puncak, yang menuntut beban nyata dari RH-007

Itu terlalu cepat menyerah. Biaya **per tulis** bisa diukur langsung terhadap database
nyata, dan angka per-tulis itulah yang menentukan apakah menulis satu baris shadow per
penawaran masih wajar pada trafik puncak. Yang benar-benar butuh beban HTTP penuh (seed
order, token, dispatch hidup) adalah pengukuran end-to-end — dan itu tidak diklaim di sini.

## Cara mengukur

`backend/order-service/internal/repository/ride_shadow_benchmark_test.go`, memakai jalur
tulis yang sesungguhnya (`PostgresRideShadowRepository.RecordShadow` → satu INSERT ke
`ride_shadow_records` dengan 22 kolom), bukan tiruan.

```text
TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL=… \
go test ./internal/repository -run '^$' -bench BenchmarkRideShadowWrite -benchtime=40x
```

Hasil:

```text
BenchmarkRideShadowWrite-16   40   2795985 ns/op   41.00 leftover_rows
ok  tembus/order-service/internal/repository  0.321s
```

## Angka dan artinya

| Metrik | Nilai |
|---|---|
| Biaya per tulis shadow | **≈ 2,8 ms** (2.795.985 ns/op) |
| Throughput satu koneksi | ≈ **357 tulis/detik** |
| Baris tertinggal permanen | **41** (40 iterasi + 1) |

Implikasi pada trafik puncak, dinyatakan sebagai aritmetika bukan klaim:

- Pada 357 tulis/detik per koneksi, satu baris shadow per penawaran berarti **satu
  koneksi database praktis jenuh** pada ~357 penawaran/detik — jauh di atas beban ride
  saat ini, tetapi bukan tak terbatas.
- Karena tulis shadow berjalan di jalur dispatch (bukan asinkron), latensi ini ikut
  menambah waktu respons penawaran bila dijalankan inline.

## Kaveat yang harus dibaca bersama angka itu

1. **Diukur lewat proksi `127.0.0.1:15432` (socat → container).** Proksi menambah satu
   hop jaringan, jadi angka ini **memuat ongkos proksi** dan cenderung **lebih tinggi**
   daripada INSERT langsung di produksi. Angka produksi harus diukur ulang di sana.
2. **Bukan beban HTTP penuh.** Yang diukur adalah biaya tulis; tidak ada quote, dispatch,
   atau antrean yang terlibat.
3. **41 baris tidak bisa dihapus.** Tabel punya trigger
   `trg_ride_shadow_records_immutable` yang menolak UPDATE dan DELETE. Setiap baris
   benchmark diberi `correlation_id` berawalan `rh008-benchmark-` supaya bisa dikenali
   dan, bila perlu, dipindahkan manual dengan hak istimewa. Ini konsekuensi nyata dari
   tabel append-only, bukan kelalaian yang disembunyikan.

## Yang tetap terbuka

Angka produksi sesungguhnya (tanpa proksi, dengan beban dispatch nyata) tetap butuh
pengukuran di lingkungan staging/produksi. Yang sudah tidak terbuka: klaim bahwa biaya
per-tulis "belum diketahui". Sekarang ia diketahui beserta batas pengukurannya.
