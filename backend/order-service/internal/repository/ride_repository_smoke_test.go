package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"tembus/order-service/internal/domain"
)

// Smoke repository ride: setiap metode publik dijalankan ke Postgres SUNGGUHAN.
//
// Latar belakang (docs/bug-sweep/RIDE-REPO-SMOKE.md): test ride yang ada banyak
// memakai sqlmock, yang mencocokkan SQL sebagai regex dan tidak pernah mengirim
// pernyataan ke Postgres. Itu sebabnya seluruh kelas galat skema - kolom hilang,
// tipe tidak cocok, FK salah - tidak terlihat sama sekali.
//
// Setiap metode di bawah dipanggil minimal sekali dengan fixture sah. Kegagalan
// yang muncul adalah bug nyata, bukan soal gaya penulisan test.

func openRideSmokeDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEMBUS_TEST_DATABASE_URL")
	}
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("database DSN wajib di CI untuk smoke repository ride")
		}
		t.Skip("skip: butuh TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL / TEMBUS_TEST_DATABASE_URL")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// rideSmokeFixture menyimpan ID yang dibuat agar cleanup presisi.
type rideSmokeFixture struct {
	MerchantID string
	CustomerID string
	CourierID  string
	// CourierUserID dipakai kolom yang ber-FK ke users (mis.
	// ride_audio_recordings.courier_id), sedangkan CourierID adalah id
	// courier_profiles. Dua hal berbeda; menukarnya menghasilkan pelanggaran FK.
	CourierUserID string
	OrderID       string
}

// seedRideSmoke membuat user (customer + courier profile), merchant, dan satu
// order ride yang menjadi sasaran metode repository.
func seedRideSmoke(t *testing.T, ctx context.Context, db *sql.DB) rideSmokeFixture {
	t.Helper()
	var f rideSmokeFixture

	// Customer.
	f.CustomerID = uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role, status, is_verified)
		VALUES ($1, $2, 'Ride Smoke Customer', 'customer', 'active', true)`,
		f.CustomerID, "+62884"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed customer: %v", err)
	}

	// Courier beserta profilnya (dipakai audio session dan abuse).
	courierUserID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role, status, is_verified)
		VALUES ($1, $2, 'Ride Smoke Courier', 'courier', 'active', true)`,
		courierUserID, "+62884"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed courier user: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO courier_profiles (
			user_id, onboarding_status, verification_status, is_verified, onboarding_checklist
		) VALUES ($1, 'ACTIVE', 'approved', TRUE, '{"passed": true}'::jsonb)
		RETURNING id::text`, courierUserID).Scan(&f.CourierID); err != nil {
		t.Fatalf("seed courier profile: %v", err)
	}
	f.CourierUserID = courierUserID

	// Merchant (order ride tetap butuh merchant_id NOT NULL di skema ini).
	merchantUserID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role, status, is_verified)
		VALUES ($1, $2, 'Ride Smoke Merchant', 'merchant', 'active', true)`,
		merchantUserID, "+62884"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed merchant user: %v", err)
	}
	f.MerchantID = uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO merchants (id, user_id, nama_toko, alamat, market_code, is_open)
		VALUES ($1, $2, 'Ride Smoke Merchant', 'Jl. Smoke No. 1', 'id-jk', TRUE)`,
		f.MerchantID, merchantUserID); err != nil {
		t.Fatalf("seed merchant: %v", err)
	}

	// Order ride (status delivered = terminal, agar trigger leg tidak menuntut leg).
	f.OrderID = uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO orders (
			id, order_number, customer_id, merchant_id, model, status,
			pickup_location, pickup_address, dropoff_location, dropoff_address,
			base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			service_category, service_sub_type, service_code
		) VALUES ($1, $2, $3, $4, 'p2p', 'delivered',
			ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'smoke pickup',
			ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'smoke dropoff',
			15000, 15000, 0, 0, 'ride_hailing', NULL, 'ride_bike')`,
		f.OrderID, "rsm-"+f.OrderID[:12], f.CustomerID, f.MerchantID); err != nil {
		t.Fatalf("seed order: %v", err)
	}

	t.Cleanup(func() {
		bg := context.Background()
		// Anak dulu, induk terakhir. Urutan ini ditentukan oleh FK yang benar-
		// benar ada, bukan tebakan: `orders` tertahan oleh refunds,
		// merchant_statement_entries, disputes, dan order_legs.
		//
		// Nama tabel di sini HARUS yang benar-benar ada. Versi pertama memakai
		// ride_lost_item_cases / ride_audio_uploads / ride_audio_sessions yang
		// tidak pernah ada di skema; galatnya ditelan `_, _ =` sehingga cleanup
		// gagal diam-diam di lokal. Gate PREPARE menangkapnya sebagai 42P01 di CI.
		//
		// Setiap galat DILAPORKAN, bukan ditelan. Versi sebelumnya memakai
		// `_, _ =` sehingga nama tabel yang salah tertelan dan baru terlihat
		// sebagai sisa data pada run kedua gate dua-run.
		steps := []struct {
			label string
			query string
			args  []interface{}
		}{
			{"merchant_statement_entries", `DELETE FROM merchant_statement_entries WHERE order_id = $1`, []interface{}{f.OrderID}},
			{"refunds", `DELETE FROM refunds WHERE order_id = $1`, []interface{}{f.OrderID}},
			{"disputes", `DELETE FROM disputes WHERE order_id = $1`, []interface{}{f.OrderID}},
			{"ride_booked_passengers", `DELETE FROM ride_booked_passengers WHERE order_id = $1`, []interface{}{f.OrderID}},
			{"ride_audio_consents", `DELETE FROM ride_audio_consents WHERE order_id = $1`, []interface{}{f.OrderID}},
			{"ride_audio_recordings", `DELETE FROM ride_audio_recordings WHERE order_id = $1`, []interface{}{f.OrderID}},
			{"order_events", `DELETE FROM order_events WHERE order_id = $1`, []interface{}{f.OrderID}},
			{"order_legs", `DELETE FROM order_legs WHERE order_id = $1`, []interface{}{f.OrderID}},
			{"orders", `DELETE FROM orders WHERE id = $1`, []interface{}{f.OrderID}},
			{"merchants", `DELETE FROM merchants WHERE id = $1`, []interface{}{f.MerchantID}},
			{"courier_profiles", `DELETE FROM courier_profiles WHERE id = $1`, []interface{}{f.CourierID}},
			{"users", `DELETE FROM users WHERE id IN ($1, $2, $3)`, []interface{}{f.CustomerID, courierUserID, merchantUserID}},
		}
		for _, s := range steps {
			if _, err := db.ExecContext(bg, s.query, s.args...); err != nil {
				t.Errorf("cleanup %s: %v", s.label, err)
				return
			}
		}
	})

	return f
}

func TestRideAudioRepositorySmoke(t *testing.T) {
	db := openRideSmokeDB(t)
	ctx := context.Background()
	f := seedRideSmoke(t, ctx, db)
	repo := NewPostgresRepository(db, db, placeholderSweepConfig{})

	// OpenRideAudioSession
	if err := repo.OpenRideAudioSession(ctx, f.OrderID, f.CourierUserID, time.Now().Add(24*time.Hour)); err != nil {
		t.Fatalf("OpenRideAudioSession: %v", err)
	}

	// SaveRideAudioConsent + ListRideAudioConsents
	consent := domain.RideAudioConsent{
		OrderID: f.OrderID, Party: domain.RideAudioPartyCourier,
		UserID: f.CourierUserID, PolicyVersion: "smoke-v1",
	}
	if err := repo.SaveRideAudioConsent(ctx, consent); err != nil {
		t.Fatalf("SaveRideAudioConsent: %v", err)
	}
	consents, err := repo.ListRideAudioConsents(ctx, f.OrderID)
	if err != nil {
		t.Fatalf("ListRideAudioConsents: %v", err)
	}
	if len(consents) == 0 {
		t.Fatal("ListRideAudioConsents kosong setelah consent disimpan")
	}

	// StoreRideAudioUpload + GetRideAudioRecording + LoadRideAudioCiphertext
	upload := domain.RideAudioUpload{
		OrderID: f.OrderID, CourierID: f.CourierUserID,
		Ciphertext: []byte("cipher"), Nonce: []byte("nonce12byte!"),
		KeyVersion: 1,
		// Constraint ride_audio_recordings_sha256_check mensyaratkan hex 64
		// karakter; nilai pendek ditolak database sebelum repository sempat
		// menulis apa pun.
		SHA256:          "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		SizeBytes:       6,
		DurationSeconds: 30, ContentType: "audio/webm",
		RecordedAt: time.Now().UTC(),
	}
	if err := repo.StoreRideAudioUpload(ctx, upload); err != nil {
		t.Fatalf("StoreRideAudioUpload: %v", err)
	}
	if _, err := repo.GetRideAudioRecording(ctx, f.OrderID); err != nil {
		t.Fatalf("GetRideAudioRecording: %v", err)
	}
	if _, err := repo.LoadRideAudioCiphertext(ctx, f.OrderID); err != nil {
		t.Fatalf("LoadRideAudioCiphertext: %v", err)
	}

	// WriteRideAudioAudit
	if err := repo.WriteRideAudioAudit(ctx, f.CourierUserID, "smoke.audio.open", f.OrderID, []byte(`{"ok":true}`)); err != nil {
		t.Fatalf("WriteRideAudioAudit: %v", err)
	}

	// PurgeExpiredRideAudio: tidak ada yang kedaluwarsa, yang penting SQL-nya jalan.
	if _, err := repo.PurgeExpiredRideAudio(ctx, time.Now(), 10); err != nil {
		t.Fatalf("PurgeExpiredRideAudio: %v", err)
	}

	// AttachRideAudioIncident: rekaman harus sudah ada (dibuat StoreRideAudioUpload
	// di atas), lalu ditautkan ke satu insiden keselamatan.
	incidentID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO safety_incidents (
			id, reporter_id, market_code, category, severity, state, escalation_state, context
		) VALUES ($1, $2, 'ID-JK', 'harassment', 'HIGH', 'OPEN', 'NONE', '{}'::jsonb)`,
		incidentID, f.CourierUserID); err != nil {
		t.Fatalf("seed safety incident: %v", err)
	}
	t.Cleanup(func() {
		// Urutan FK: rekaman lebih dulu dilepas dari insiden, baru insidennya
		// dihapus. Galat dilaporkan supaya insiden yang tertinggal tidak lolos
		// diam-diam ke run berikutnya.
		if _, err := db.ExecContext(context.Background(),
			`UPDATE ride_audio_recordings SET incident_id = NULL WHERE order_id = $1`, f.OrderID); err != nil {
			t.Errorf("cleanup lepas insiden dari rekaman: %v", err)
			return
		}
		if _, err := db.ExecContext(context.Background(),
			`DELETE FROM safety_incidents WHERE id = $1`, incidentID); err != nil {
			t.Errorf("cleanup safety_incidents: %v", err)
		}
	})
	if err := repo.AttachRideAudioIncident(ctx, f.OrderID, incidentID); err != nil {
		t.Fatalf("AttachRideAudioIncident: %v", err)
	}
	var attachedIncident sql.NullString
	if err := db.QueryRowContext(ctx, `
		SELECT incident_id::text FROM ride_audio_recordings WHERE order_id = $1`, f.OrderID).
		Scan(&attachedIncident); err != nil {
		t.Fatalf("read attached incident: %v", err)
	}
	if !attachedIncident.Valid || attachedIncident.String != incidentID {
		t.Fatalf("incident_id = %v, want %s", attachedIncident, incidentID)
	}
}

func TestRideBookedPassengerRepositorySmoke(t *testing.T) {
	db := openRideSmokeDB(t)
	ctx := context.Background()
	f := seedRideSmoke(t, ctx, db)
	repo := NewRideBookedPassengerRepository(db)

	consentAt := time.Now().UTC()
	passenger := domain.RideBookedPassenger{
		OrderID: f.OrderID, BookedByID: f.CustomerID, PassengerID: uuid.NewString(),
		Relationship:  domain.RidePassengerFamily,
		PassengerName: "Penumpang Smoke", PassengerPhone: "+62884000001",
		ConsentGiven: true, ConsentAt: &consentAt,
	}
	if err := repo.SaveRideBookedPassenger(ctx, passenger); err != nil {
		t.Fatalf("SaveRideBookedPassenger: %v", err)
	}
	got, err := repo.GetRideBookedPassenger(ctx, f.OrderID)
	if err != nil {
		t.Fatalf("GetRideBookedPassenger: %v", err)
	}
	if got == nil || got.PassengerName != passenger.PassengerName {
		t.Fatalf("GetRideBookedPassenger = %+v, want nama %q", got, passenger.PassengerName)
	}
	if err := repo.MarkRideBookedPassengerNotified(ctx, f.OrderID); err != nil {
		t.Fatalf("MarkRideBookedPassengerNotified: %v", err)
	}
	if err := repo.PurgeRideBookedPassengerPhone(ctx, f.OrderID); err != nil {
		t.Fatalf("PurgeRideBookedPassengerPhone: %v", err)
	}
	if _, err := repo.PurgeExpiredRideBookedPassengerPhones(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("PurgeExpiredRideBookedPassengerPhones: %v", err)
	}
}

func TestRideLostItemRepositorySmoke(t *testing.T) {
	db := openRideSmokeDB(t)
	ctx := context.Background()
	f := seedRideSmoke(t, ctx, db)
	repo := NewRideLostItemRepository(db)

	disputeID, err := repo.CreateRideLostItemCase(ctx, domain.RideLostItemCase{
		OrderID: f.OrderID, OpenedBy: f.CustomerID,
		// Kategori wajib "barang_hilang": domain menolak nilai lain sebelum
		// menyentuh database.
		Category: domain.RideLostItemCategory, Description: "telepon tertinggal di kursi belakang",
		EvidenceURLs: []string{"https://example.test/evidence.jpg"},
		Status:       "open",
	})
	if err != nil {
		t.Fatalf("CreateRideLostItemCase: %v", err)
	}
	if disputeID == "" {
		t.Fatal("CreateRideLostItemCase mengembalikan id kosong")
	}
}
