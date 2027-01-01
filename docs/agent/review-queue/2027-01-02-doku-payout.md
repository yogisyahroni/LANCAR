# Review queue - DOKU-PAYOUT

- task: DOKU-PAYOUT (DOKU Kirim payout adapter + consumer pending safety)
- tags: [REVIEW:money] [REVIEW:pii]
- reason: alur uang keluar berubah di tiga layer. Verifier harus memeriksa:
  (1) adapter DOKU menandatangani B2B token SHA256withRSA atas `clientID|timestamp`
  dan setiap request SNAP memakai HMAC_SHA512 atas `POST:path:token:lower(hex(sha256(body))):timestamp`
  dengan `EndpointUrl` berupa path saja; header `X-TIMESTAMP`, `X-PARTNER-ID`,
  `X-EXTERNAL-ID`, `CHANNEL-ID`, `Authorization: Bearer` terkirim.
  (2) Account Inquiry wajib sukses `2004200` dan mengembalikan `sessionId` sebelum
  Transfer Bank; tanpa itu transfer tidak boleh dikirim.
  (3) mapping status: `2004300` selesai, `2024300` pending; transport error setelah
  request terkirim, HTTP 2xx tanpa kode PAID, `4094301`, `5044300`, dan HTTP 5xx
  menjadi pending (bukan gagal) agar tidak memicu reversal atau transfer kedua.
  (4) payment-service: status pending tidak boleh memicu `finalizeDisbursement`
  COMPLETED maupun reversal; hanya completed yang final. Untuk provider `doku`
  hanya `status=completed` eksplisit yang dianggap selesai; 2xx kosong/malformed/
  terpotong menjadi pending.
  (5) order-service: respons 2xx pending tidak boleh `UpdateCompleted`, tidak menulis
  jurnal rilis, tidak mengirim notifikasi, dan tidak requeue/`markFailed`. Baris
  settlement tetap PROCESSING untuk rekonsiliasi manual (belum ada worker status).
  (6) fail-closed: kunci privat hilang, bank tidak dikenal, atau identitas pengirim
  kosong harus error sebelum transfer; tidak ada rahasia/PII di log.
  (7) konfigurasi `DOKU_PRIVATE_KEY*`, `DOKU_SENDER_*` (PII), `DOKU_PAYOUT_*` hanya
  lolos dari env; tidak ada nilai rahasia di repo.
- note: live sandbox B2B token terverifikasi HTTP 200 `2007300` (2027-01-02), tetapi
  Account Inquiry/Check Status ditolak HTTP 403 `4034215`/`4035315` dan dashboard
  Kirimdoku HTTP 400 `BS02` karena partner/brand belum terdaftar di Kirim DOKU.
  Aktivasi butuh DOKU Sales/Integration (KD SNAP partner onboarding, approval ASPI);
  runbook ada di `docs/runbooks/doku-kirim-payout.md`. Worker rekonsiliasi pending dan
  sumber phone beneficiary per user masih terbuka. VERIFIER independen sudah menandatangani
  PASS untuk kode lokal di `docs/agent/verification/DOKU-PAYOUT.md` (termasuk 4 mutasi
  jalur uang dan addendum test branch pending `a4eaacc7`); clearance owner belum diberikan,
  entri ini tetap di review queue sampai pemilik mencabutnya.
- evidence: docs/task-evidence/DOKU-PAYOUT.md
