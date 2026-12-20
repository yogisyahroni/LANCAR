package repository

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"tembus/order-service/internal/domain"

	"github.com/google/uuid"
)

// F8: satu sesi rekaman per order, unggahan idempoten per sha, purge retensi
// transaksional (rekaman berinsiden tidak ikut terhapus), dan setiap akses
// playback meninggalkan satu baris audit.
func TestRideAudioRepository(t *testing.T) {
	db := openRideAudioTestDB(t)
	ctx := context.Background()
	customerID, driverID := rideSettlementUsers(t, ctx, db)
	repo := NewPostgresRepository(db, db, nil)
	key := bytes.Repeat([]byte{0x42}, 32)

	seal := func(t *testing.T, plain string) ([]byte, []byte, string) {
		t.Helper()
		ciphertext, nonce, err := domain.SealRideAudio([]byte(plain), key)
		if err != nil {
			t.Fatalf("seal audio: %v", err)
		}
		return ciphertext, nonce, domain.HashRideAudioSHA256(ciphertext)
	}
	uploadOf := func(orderID string, ciphertext, nonce []byte, sha string) domain.RideAudioUpload {
		return domain.RideAudioUpload{
			OrderID:         orderID,
			CourierID:       driverID,
			Ciphertext:      ciphertext,
			Nonce:           nonce,
			KeyVersion:      domain.RideAudioKeyVersion,
			SHA256:          sha,
			SizeBytes:       int64(len(ciphertext)),
			DurationSeconds: 42,
			ContentType:     "audio/mp4",
			RecordedAt:      time.Now().UTC(),
		}
	}

	t.Run("start sekali sukses lalu konflik", func(t *testing.T) {
		orderID := insertRideAudioOrder(t, ctx, db, customerID, driverID)
		cleanupRideAudioRows(t, db, orderID)
		retention := time.Now().UTC().Add(5 * 24 * time.Hour)

		if err := repo.OpenRideAudioSession(ctx, orderID, driverID, retention); err != nil {
			t.Fatalf("start sesi pertama: %v", err)
		}
		if err := repo.OpenRideAudioSession(ctx, orderID, driverID, retention); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("start kedua harus ErrConflict, dapat %v", err)
		}
		meta, err := repo.GetRideAudioRecording(ctx, orderID)
		if err != nil {
			t.Fatalf("baca metadata sesi: %v", err)
		}
		if meta.Status != domain.RideAudioStatusRecording || meta.CourierID != driverID || meta.HasCiphertext {
			t.Fatalf("metadata sesi tidak sesuai: status=%s courier_sama=%v has_ciphertext=%v",
				meta.Status, meta.CourierID == driverID, meta.HasCiphertext)
		}
	})

	t.Run("dua start paralel satu konflik", func(t *testing.T) {
		orderID := insertRideAudioOrder(t, ctx, db, customerID, driverID)
		cleanupRideAudioRows(t, db, orderID)
		retention := time.Now().UTC().Add(24 * time.Hour)

		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				errs[idx] = repo.OpenRideAudioSession(ctx, orderID, driverID, retention)
			}(i)
		}
		wg.Wait()
		var okCount, conflictCount int
		for _, err := range errs {
			switch {
			case err == nil:
				okCount++
			case errors.Is(err, domain.ErrConflict):
				conflictCount++
			default:
				t.Fatalf("error tak terduga dari start paralel: %v", err)
			}
		}
		if okCount != 1 || conflictCount != 1 {
			t.Fatalf("harus satu sukses dan satu konflik, dapat sukses=%d konflik=%d", okCount, conflictCount)
		}
	})

	t.Run("consent duplikat sukses dan urut waktu", func(t *testing.T) {
		orderID := insertRideAudioOrder(t, ctx, db, customerID, driverID)
		cleanupRideAudioRows(t, db, orderID)
		courier := domain.RideAudioConsent{
			OrderID: orderID, Party: domain.RideAudioPartyCourier,
			UserID: driverID, PolicyVersion: "2026-12-01",
		}
		if err := repo.SaveRideAudioConsent(ctx, courier); err != nil {
			t.Fatalf("simpan consent kurir: %v", err)
		}
		if err := repo.SaveRideAudioConsent(ctx, courier); err != nil {
			t.Fatalf("retry consent harus sukses, dapat %v", err)
		}
		customer := domain.RideAudioConsent{
			OrderID: orderID, Party: domain.RideAudioPartyCustomer,
			UserID: customerID, PolicyVersion: "2026-12-01",
		}
		if err := repo.SaveRideAudioConsent(ctx, customer); err != nil {
			t.Fatalf("simpan consent penumpang: %v", err)
		}

		consents, err := repo.ListRideAudioConsents(ctx, orderID)
		if err != nil {
			t.Fatalf("baca daftar consent: %v", err)
		}
		if len(consents) != 2 {
			t.Fatalf("consent harus dua, dapat %d", len(consents))
		}
		// Waktu kedua insert bisa sama di resolusi mikrodetik, jadi urutan
		// dibuktikan dengan memundurkan timestamp kurir lebih dulu.
		if _, err := db.ExecContext(ctx,
			`UPDATE ride_audio_consents SET consented_at = now() - interval '1 hour'
			 WHERE order_id = $1 AND party = 'COURIER'`, orderID); err != nil {
			t.Fatalf("mundurkan timestamp consent kurir: %v", err)
		}
		consents, err = repo.ListRideAudioConsents(ctx, orderID)
		if err != nil {
			t.Fatalf("baca ulang daftar consent: %v", err)
		}
		if len(consents) != 2 || consents[0].Party != domain.RideAudioPartyCourier {
			t.Fatalf("consent harus urut waktu dengan kurir lebih dulu, dapat %+v", consents)
		}
	})

	t.Run("upload idempoten per sha", func(t *testing.T) {
		orderID := insertRideAudioOrder(t, ctx, db, customerID, driverID)
		cleanupRideAudioRows(t, db, orderID)
		if err := repo.OpenRideAudioSession(ctx, orderID, driverID, time.Now().UTC().Add(5*24*time.Hour)); err != nil {
			t.Fatalf("start sesi: %v", err)
		}

		ciphertext, nonce, sha := seal(t, "rekaman pertama")
		upload := uploadOf(orderID, ciphertext, nonce, sha)
		if err := repo.StoreRideAudioUpload(ctx, upload); err != nil {
			t.Fatalf("unggah rekaman: %v", err)
		}
		if err := repo.StoreRideAudioUpload(ctx, upload); err != nil {
			t.Fatalf("retry sha sama harus sukses, dapat %v", err)
		}
		meta, err := repo.GetRideAudioRecording(ctx, orderID)
		if err != nil {
			t.Fatalf("baca metadata unggahan: %v", err)
		}
		if meta.Status != domain.RideAudioStatusUploaded || !meta.HasCiphertext ||
			meta.SHA256 == nil || *meta.SHA256 != sha ||
			meta.SizeBytes == nil || *meta.SizeBytes != int64(len(ciphertext)) ||
			meta.DurationSeconds == nil || *meta.DurationSeconds != 42 {
			t.Fatalf("metadata unggahan tidak sesuai: %+v", meta)
		}

		_, _, otherSHA := seal(t, "rekaman pengganti")
		other := uploadOf(orderID, ciphertext, nonce, otherSHA)
		if err := repo.StoreRideAudioUpload(ctx, other); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("unggahan isi berbeda harus ErrConflict, dapat %v", err)
		}

		noSessionOrder := insertRideAudioOrder(t, ctx, db, customerID, driverID)
		cleanupRideAudioRows(t, db, noSessionOrder)
		if err := repo.StoreRideAudioUpload(ctx, uploadOf(noSessionOrder, ciphertext, nonce, sha)); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("unggahan tanpa sesi harus ErrNotFound, dapat %v", err)
		}
	})

	t.Run("tautkan insiden idempoten dan tolak ganti", func(t *testing.T) {
		orderID := insertRideAudioOrder(t, ctx, db, customerID, driverID)
		incidentA := insertRideAudioIncident(t, ctx, db, customerID, orderID)
		incidentB := insertRideAudioIncident(t, ctx, db, customerID, orderID)
		cleanupRideAudioRows(t, db, orderID)

		if err := repo.OpenRideAudioSession(ctx, orderID, driverID, time.Now().UTC().Add(48*time.Hour)); err != nil {
			t.Fatalf("start sesi: %v", err)
		}
		ciphertext, nonce, sha := seal(t, "rekaman insiden")
		if err := repo.StoreRideAudioUpload(ctx, uploadOf(orderID, ciphertext, nonce, sha)); err != nil {
			t.Fatalf("unggah rekaman insiden: %v", err)
		}

		if err := repo.AttachRideAudioIncident(ctx, orderID, incidentA); err != nil {
			t.Fatalf("tautkan insiden pertama: %v", err)
		}
		if err := repo.AttachRideAudioIncident(ctx, orderID, incidentA); err != nil {
			t.Fatalf("retry tautkan insiden sama harus sukses, dapat %v", err)
		}
		if err := repo.AttachRideAudioIncident(ctx, orderID, incidentB); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("tautkan insiden lain harus ErrConflict, dapat %v", err)
		}
		meta, err := repo.GetRideAudioRecording(ctx, orderID)
		if err != nil {
			t.Fatalf("baca metadata tertaut: %v", err)
		}
		if meta.IncidentID == nil || *meta.IncidentID != incidentA {
			t.Fatalf("insiden tertaut harus %s, dapat %v", incidentA, meta.IncidentID)
		}

		noSessionOrder := insertRideAudioOrder(t, ctx, db, customerID, driverID)
		cleanupRideAudioRows(t, db, noSessionOrder)
		if err := repo.AttachRideAudioIncident(ctx, noSessionOrder, incidentA); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("tautkan tanpa rekaman harus ErrNotFound, dapat %v", err)
		}
	})

	t.Run("purge retensi menghormati insiden", func(t *testing.T) {
		expiredOrder := insertRideAudioOrder(t, ctx, db, customerID, driverID)
		incidentOrder := insertRideAudioOrder(t, ctx, db, customerID, driverID)
		incidentID := insertRideAudioIncident(t, ctx, db, customerID, incidentOrder)
		activeOrder := insertRideAudioOrder(t, ctx, db, customerID, driverID)
		cleanupRideAudioRows(t, db, expiredOrder, incidentOrder, activeOrder)

		past := time.Now().UTC().Add(-time.Hour)
		for _, orderID := range []string{expiredOrder, incidentOrder} {
			if err := repo.OpenRideAudioSession(ctx, orderID, driverID, past); err != nil {
				t.Fatalf("start sesi kedaluwarsa %s: %v", orderID, err)
			}
			ciphertext, nonce, sha := seal(t, "rekaman kedaluwarsa "+orderID)
			if err := repo.StoreRideAudioUpload(ctx, uploadOf(orderID, ciphertext, nonce, sha)); err != nil {
				t.Fatalf("unggah rekaman kedaluwarsa %s: %v", orderID, err)
			}
		}
		if err := repo.AttachRideAudioIncident(ctx, incidentOrder, incidentID); err != nil {
			t.Fatalf("tautkan insiden rekaman kedaluwarsa: %v", err)
		}
		if err := repo.OpenRideAudioSession(ctx, activeOrder, driverID, time.Now().UTC().Add(72*time.Hour)); err != nil {
			t.Fatalf("start sesi aktif: %v", err)
		}
		activePlain := "rekaman masih aktif"
		activeCiphertext, activeNonce, activeSHA := seal(t, activePlain)
		if err := repo.StoreRideAudioUpload(ctx, uploadOf(activeOrder, activeCiphertext, activeNonce, activeSHA)); err != nil {
			t.Fatalf("unggah rekaman aktif: %v", err)
		}

		purged, err := repo.PurgeExpiredRideAudio(ctx, time.Now().UTC(), 5000)
		if err != nil {
			t.Fatalf("purge retensi: %v", err)
		}
		if purged < 1 {
			t.Fatalf("purge harus menghapus minimal satu rekaman, dapat %d", purged)
		}

		expiredMeta, err := repo.GetRideAudioRecording(ctx, expiredOrder)
		if err != nil {
			t.Fatalf("baca metadata terpurgasi: %v", err)
		}
		if expiredMeta.Status != domain.RideAudioStatusPurged || expiredMeta.PurgedAt == nil || expiredMeta.HasCiphertext {
			t.Fatalf("rekaman kedaluwarsa harus terpurgasi penuh, dapat %+v", expiredMeta)
		}
		if _, err := repo.LoadRideAudioCiphertext(ctx, expiredOrder); !errors.Is(err, domain.ErrRideAudioNotPlayable) {
			t.Fatalf("isi rekaman terpurgasi harus ErrRideAudioNotPlayable, dapat %v", err)
		}

		incidentMeta, err := repo.GetRideAudioRecording(ctx, incidentOrder)
		if err != nil {
			t.Fatalf("baca metadata berinsiden: %v", err)
		}
		if incidentMeta.Status != domain.RideAudioStatusUploaded || !incidentMeta.HasCiphertext || incidentMeta.PurgedAt != nil {
			t.Fatalf("rekaman berinsiden tidak boleh ikut terpurgasi, dapat %+v", incidentMeta)
		}

		activeMeta, err := repo.GetRideAudioRecording(ctx, activeOrder)
		if err != nil {
			t.Fatalf("baca metadata aktif: %v", err)
		}
		if activeMeta.Status != domain.RideAudioStatusUploaded || !activeMeta.HasCiphertext {
			t.Fatalf("rekaman dalam retensi tidak boleh terpurgasi, dapat %+v", activeMeta)
		}
		playback, err := repo.LoadRideAudioCiphertext(ctx, activeOrder)
		if err != nil {
			t.Fatalf("muat ciphertext rekaman aktif: %v", err)
		}
		plain, err := domain.OpenRideAudio(playback.Ciphertext, playback.Nonce, key)
		if err != nil {
			t.Fatalf("buka rekaman aktif: %v", err)
		}
		if string(plain) != activePlain {
			t.Fatalf("plaintext tidak sesuai: %q", string(plain))
		}
	})

	t.Run("audit akses tercatat satu baris", func(t *testing.T) {
		orderID := insertRideAudioOrder(t, ctx, db, customerID, driverID)
		// audit_logs append-only (trigger menolak DELETE), jadi baris audit
		// dibiarkan. target_id memakai UUID order unik per run sehingga hitungan
		// di bawah tidak pernah tercampur run lain.
		payload := []byte(`{"purpose":"incident_review"}`)
		if err := repo.WriteRideAudioAudit(ctx, customerID, "ride_audio.playback", orderID, payload); err != nil {
			t.Fatalf("tulis audit akses: %v", err)
		}
		var count int
		var stored string
		if err := db.QueryRowContext(ctx,
			`SELECT COUNT(*), COALESCE(MAX(payload), '') FROM audit_logs
			 WHERE action = 'ride_audio.playback' AND target_id = $1`, orderID).Scan(&count, &stored); err != nil {
			t.Fatalf("baca audit akses: %v", err)
		}
		if count != 1 || stored != string(payload) {
			t.Fatalf("audit harus satu baris dengan payload sama, dapat count=%d payload=%q", count, stored)
		}
	})
}

// openRideAudioTestDB fails hard in CI, where the database is always provided,
// so a missing DSN there is a real misconfiguration and must not be skipped
// away. Outside CI a missing DSN only means "this developer did not export
// one", so the test skips with a clear message instead of turning `make test`
// red on a laptop. The canary stays active exactly where it matters.
func openRideAudioTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL wajib diisi untuk test integrasi rekaman audio (CI)")
		}
		t.Skip("skip: TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diisi; test integrasi rekaman audio butuh Postgres, jalankan dengan DSN untuk mengaktifkannya")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("buka postgres: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}
	return db
}

// insertRideAudioOrder membuat order ride yang sedang berjalan lengkap dengan
// leg 1 berisi kurir. Trigger enforce_order_leg_lifecycle menuntut keduanya
// hadir dalam satu transaksi untuk status on_trip.
func insertRideAudioOrder(t *testing.T, ctx context.Context, db *sql.DB, customerID, courierID string) string {
	t.Helper()
	orderID := uuid.NewString()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("mulai transaksi order rekaman audio: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO orders
			(id, order_number, customer_id, model, status, pickup_location, pickup_address,
			 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			 service_category)
		VALUES ($1, $2, $3, 'p2p', 'on_trip',
			ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup ride audio',
			ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff ride audio',
			30000, 30000, 0, 0, 'ride_hailing')`,
		orderID, "ride-audio-"+orderID[:12], customerID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("insert order rekaman audio: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_legs (order_id, leg_number, status, courier_id, assigned_at, assigned_fee_idr)
		VALUES ($1, 1, 'in_transit', $2, NOW(), 10000)`,
		orderID, courierID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("insert leg order rekaman audio: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit order rekaman audio: %v", err)
	}
	t.Cleanup(func() {
		// order_legs dan trigger eksekusi menolak penghapusan selama order
		// aktif, jadi order ditutup dulu baru leg dan order dihapus.
		if _, err := db.ExecContext(context.Background(), `UPDATE orders SET status = 'completed' WHERE id = $1`, orderID); err != nil {
			t.Errorf("tutup order rekaman %s: %v", orderID, err)
		}
		if _, err := db.ExecContext(context.Background(), `DELETE FROM order_legs WHERE order_id = $1`, orderID); err != nil {
			t.Errorf("hapus leg rekaman %s: %v", orderID, err)
		}
		if _, err := db.ExecContext(context.Background(), `DELETE FROM orders WHERE id = $1`, orderID); err != nil {
			t.Errorf("hapus order rekaman %s: %v", orderID, err)
		}
	})
	return orderID
}

// insertRideAudioIncident membuat laporan insiden nyata supaya FK playback
// diuji terhadap baris sungguhan, bukan id karangan.
func insertRideAudioIncident(t *testing.T, ctx context.Context, db *sql.DB, reporterID, orderID string) string {
	t.Helper()
	incidentID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO safety_incidents (id, reporter_id, order_id, market_code, category, severity)
		VALUES ($1, $2, $3, 'ID-JKT', 'harassment', 'HIGH')`,
		incidentID, reporterID, orderID); err != nil {
		t.Fatalf("insert insiden rekaman audio: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), `DELETE FROM safety_incidents WHERE id = $1`, incidentID); err != nil {
			t.Errorf("hapus insiden rekaman %s: %v", incidentID, err)
		}
	})
	return incidentID
}

// cleanupRideAudioRows menghapus baris F8 milik order uji. Didaftarkan setelah
// insiden supaya berjalan lebih dulu dan tidak melanggar FK.
func cleanupRideAudioRows(t *testing.T, db *sql.DB, orderIDs ...string) {
	t.Cleanup(func() {
		for _, orderID := range orderIDs {
			if _, err := db.ExecContext(context.Background(),
				`DELETE FROM ride_audio_consents WHERE order_id = $1`, orderID); err != nil {
				t.Errorf("hapus consent rekaman %s: %v", orderID, err)
			}
			if _, err := db.ExecContext(context.Background(),
				`DELETE FROM ride_audio_recordings WHERE order_id = $1`, orderID); err != nil {
				t.Errorf("hapus rekaman %s: %v", orderID, err)
			}
		}
	})
}
