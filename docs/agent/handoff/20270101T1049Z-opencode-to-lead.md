# Handoff - opencode -> LEAD

- dari: opencode
- ke: LEAD
- dibuat: 2027-01-01T10:49Z
- topik: tambahkan target `make test-scenarios` dan catat status baseline DOKU
- menunggu: LEAD menambahkan target `test-scenarios` di `Makefile` (berkas khusus LEAD) dan memverifikasi baseline line-budget setelah commit

## Konteks

`AGENTS.md` section 15.6 mensyaratkan skenario multi-pihak dijalankan lewat
`make test-scenarios`, tetapi target tersebut belum ada di `Makefile`. `Makefile`
adalah berkas khusus LEAD (section 14.7), sehingga builder tidak menambahkannya.

Saat ini skenario dijalankan manual dengan:

```powershell
$db = (Select-String -Path .env -Pattern '^DATABASE_URL=' | ForEach-Object { $_.Line -replace '^DATABASE_URL=','' -replace '"','' })
$env:TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL=$db
cd backend/payment-service
go test ./internal/service -run 'TestWalletTopUp' -count=1 -v
```

## Yang diminta

1. Tambahkan target `test-scenarios` di `Makefile` yang menjalankan
   `go test ./internal/service -run 'TestWalletTopUp' -count=1` di
   `backend/payment-service` dengan `TEMBUS_PAYMENT_SERVICE_TEST_DATABASE_URL`
   (gagal jelas bila variabel belum diset, jangan skip diam-diam).
2. Konfirmasi tidak ada perubahan baseline yang diperlukan:
   `backend/payment-service/internal/provider/adapters_test.go` tetap 406 baris
   (baseline 406) dan `frontend/src/components/WalletWidget.tsx` turun ke 523
   baris (baseline 523). Berkas baru semuanya di bawah 300 baris.
3. Setelah commit dan push ronde ini, jalankan pemeriksaan CI dan closing duties
   ronde (graphify, vault, checklist) sesuai section 14.13 dan 17.3.

## Bukti yang sudah ada

- `cd backend/payment-service && go test ./... -count=1` dengan env database -> exit 0
- `go test ./internal/service -run 'TestWalletTopUp' -count=1` dua kali berturut-turut -> `ok`
- `python scripts/line_budget.py` -> `OK: 3234 tracked code files within budget (515 baselined).`
- evidence: `docs/task-evidence/DOKU-SANDBOX-LIFECYCLE.md`
