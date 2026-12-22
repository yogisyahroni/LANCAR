package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// F6: uji integrasi untuk data penumpang ride, terhadap PostgreSQL sungguhan.
//
// sqlmock cukup untuk membuktikan repository mengirim query yang benar, tetapi
// tidak bisa membuktikan hal yang justru paling penting di sini: bahwa skema
// benar-benar MENOLAK data yang tidak bisa dipertanggungjawabkan, dan bahwa
// replay tidak membuat baris kedua. Keduanya adalah constraint dan perilaku
// ON CONFLICT, bukan kode Go — jadi hanya bisa dibuktikan di database.
//
// Dijalankan dengan TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL (lihat Makefile).
// Tanpa itu test di-skip, bukan dianggap lulus.

func openBookedPassengerTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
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

// seedRideOrderForPassenger membuat order ride minimum yang sah beserta
// customer-nya, lalu mengembalikan order id. Kolom yang diisi hanya yang
// dibutuhkan constraint orders; sisanya memakai default skema.
func seedRideOrderForPassenger(t *testing.T, db *sql.DB) (orderID string) {
	t.Helper()
	ctx := context.Background()

	customerID := uuid.NewString()
	orderID = uuid.NewString()
	phone := "+6281" + uniquePhoneSuffix(orderID) + "09"
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, full_name, phone_number, password_hash, email, role)
		VALUES ($1, 'F6 Passenger Booker', $2, 'x', 'f6-booker-' || $3 || '@test.id', 'customer')
		ON CONFLICT (id) DO NOTHING`, customerID, phone, orderID[:8]); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	// Order dan leg ditulis dalam SATU transaksi: trigger "no execution leg"
	// dinilai saat COMMIT, jadi dua statement autocommit terpisah membuat order
	// ter-commit lebih dulu tanpa leg dan ditolak — urutan yang tidak pernah
	// terjadi di jalur produksi, yang juga membuat keduanya bersamaan.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin seed tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO orders
			(id, order_number, customer_id, model, status, pickup_location, pickup_address,
			 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			 service_category)
		VALUES ($1, $2, $3, 'can_ride', 'pending_assignment',
			ST_SetSRID(ST_MakePoint(106.8456, -6.2088), 4326), 'Jl. Sudirman 1',
			ST_SetSRID(ST_MakePoint(106.9000, -6.2500), 4326), 'Jl. Kuningan 2',
			10000, 12000, 0, 0, 'ride_hailing')`,
		orderID, "F6"+orderID[:8], customerID); err != nil {
		t.Fatalf("seed order: %v", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)
		VALUES ($1, 1, 'pending', 0)`, orderID); err != nil {
		t.Fatalf("seed order leg: %v", err)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit seed tx: %v", err)
	}

	t.Cleanup(func() {
		// Urutan FK: penumpang (anak) dulu, lalu order, terakhir users.
		// Galatnya dilaporkan, bukan ditelan - pembersihan yang gagal adalah
		// penyebab run kedua merah.
		if _, err := db.ExecContext(ctx, `DELETE FROM ride_booked_passengers WHERE order_id = $1`, orderID); err != nil {
			t.Errorf("cleanup ride_booked_passengers: %v", err)
			return
		}
		deleteFixtureOrderCascade(t, db, orderID)
		if _, err := db.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, customerID); err != nil {
			t.Errorf("cleanup users: %v", err)
		}
	})
	return orderID
}

// Replay permintaan yang sama tidak boleh menghasilkan dua baris penumpang untuk
// satu order: driver yang membaca data ganda tidak tahu mana yang benar.
func TestPostgresSaveRideBookedPassengerIsIdempotentOnReplay(t *testing.T) {
	db := openBookedPassengerTestDB(t)
	ctx := context.Background()
	orderID := seedRideOrderForPassenger(t, db)

	repo := NewRideBookedPassengerRepository(db)
	booked := domain.RideBookedPassenger{
		OrderID:        orderID,
		BookedByID:     uuid.NewString(),
		Relationship:   domain.RidePassengerFamily,
		PassengerName:  "Siti Rahma",
		PassengerPhone: "081234567890",
		ConsentGiven:   true,
	}
	for i := 0; i < 2; i++ {
		if err := repo.SaveRideBookedPassenger(ctx, booked); err != nil {
			t.Fatalf("simpan ke-%d gagal: %v", i+1, err)
		}
	}

	var count int
	if err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM ride_booked_passengers WHERE order_id = $1`, orderID).Scan(&count); err != nil {
		t.Fatalf("hitung baris: %v", err)
	}
	if count != 1 {
		t.Fatalf("replay membuat %d baris, mau tetap 1", count)
	}

	got, err := repo.GetRideBookedPassenger(ctx, orderID)
	if err != nil {
		t.Fatalf("baca kembali gagal: %v", err)
	}
	if got == nil || got.PassengerPhone != "081234567890" || !got.ConsentGiven {
		t.Fatalf("data tidak tersimpan benar: %+v", got)
	}
	if got.ConsentAt == nil {
		t.Fatal("persetujuan tersimpan tanpa waktu: tidak bisa dipertanggungjawabkan")
	}
}

// Skema harus menolak hubungan di luar daftar tertutup, walau satu jalur tulis
// melewatkan validasi aplikasi. Nilai ini dipakai driver untuk menilai risiko,
// jadi artinya tidak boleh berubah karena satu baris yang lolos.
func TestPostgresRejectsUnknownRelationshipAtSchemaLevel(t *testing.T) {
	db := openBookedPassengerTestDB(t)
	ctx := context.Background()
	orderID := seedRideOrderForPassenger(t, db)

	_, err := db.ExecContext(ctx, `
		INSERT INTO ride_booked_passengers
			(order_id, booked_by_id, relationship, passenger_name, passenger_phone, consent_given, consent_at)
		VALUES ($1, $2, 'tetangga', 'Siti Rahma', '081234567890', TRUE, now())`,
		orderID, uuid.NewString())
	if err == nil {
		t.Fatal("hubungan di luar daftar tertutup diterima skema, mau ditolak")
	}
}

// Persetujuan tanpa waktu, atau waktu tanpa persetujuan, berarti data yang tidak
// bisa dipertanggungjawabkan.
func TestPostgresRequiresConsentTimestampWithConsent(t *testing.T) {
	db := openBookedPassengerTestDB(t)
	ctx := context.Background()
	orderID := seedRideOrderForPassenger(t, db)

	_, err := db.ExecContext(ctx, `
		INSERT INTO ride_booked_passengers
			(order_id, booked_by_id, relationship, passenger_name, passenger_phone, consent_given, consent_at)
		VALUES ($1, $2, 'family', 'Siti Rahma', '081234567890', TRUE, NULL)`,
		orderID, uuid.NewString())
	if err == nil {
		t.Fatal("persetujuan tanpa waktu diterima skema, mau ditolak")
	}
}

// Nomor telepon kosong harus berarti "sudah dibersihkan", bukan "lupa diisi".
func TestPostgresRejectsEmptyPhoneWithoutPurgeTimestamp(t *testing.T) {
	db := openBookedPassengerTestDB(t)
	ctx := context.Background()
	orderID := seedRideOrderForPassenger(t, db)

	_, err := db.ExecContext(ctx, `
		INSERT INTO ride_booked_passengers
			(order_id, booked_by_id, relationship, passenger_name, passenger_phone, consent_given, consent_at)
		VALUES ($1, $2, 'friend', 'Siti Rahma', '   ', TRUE, now())`,
		orderID, uuid.NewString())
	if err == nil {
		t.Fatal("nomor kosong tanpa jejak pembersihan diterima skema, mau ditolak")
	}
}

// Inti dari keputusan bentuk tabel: nomor telepon hilang, riwayat perjalanan
// tetap ada. Kalau nomor menjadi kolom `orders`, menghapusnya berarti mengubah
// riwayat — atau membiarkannya tersimpan selamanya.
func TestPostgresPurgeKeepsTripHistory(t *testing.T) {
	db := openBookedPassengerTestDB(t)
	ctx := context.Background()
	orderID := seedRideOrderForPassenger(t, db)

	repo := NewRideBookedPassengerRepository(db)
	if err := repo.SaveRideBookedPassenger(ctx, domain.RideBookedPassenger{
		OrderID:        orderID,
		BookedByID:     uuid.NewString(),
		Relationship:   domain.RidePassengerOther,
		PassengerName:  "Budi Santoso",
		PassengerPhone: "081298765432",
		ConsentGiven:   true,
	}); err != nil {
		t.Fatalf("simpan gagal: %v", err)
	}

	if err := repo.PurgeRideBookedPassengerPhone(ctx, orderID); err != nil {
		t.Fatalf("bersihkan nomor gagal: %v", err)
	}

	got, err := repo.GetRideBookedPassenger(ctx, orderID)
	if err != nil {
		t.Fatalf("baca setelah bersih gagal: %v", err)
	}
	if got == nil {
		t.Fatal("baris penumpang hilang, mau tetap ada tanpa nomor")
	}
	if got.PassengerPhone != "" {
		t.Fatalf("nomor masih ada setelah dibersihkan: %q", got.PassengerPhone)
	}
	if got.PassengerName != "Budi Santoso" {
		t.Fatalf("nama ikut terhapus; nama dibutuhkan untuk sengketa: %q", got.PassengerName)
	}

	// Riwayat perjalanan harus tetap utuh.
	var orderCount int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM orders WHERE id = $1`, orderID).Scan(&orderCount); err != nil {
		t.Fatalf("hitung order: %v", err)
	}
	if orderCount != 1 {
		t.Fatalf("order hilang setelah pembersihan nomor (count=%d)", orderCount)
	}

	// Pembersihan harus idempoten.
	if err := repo.PurgeRideBookedPassengerPhone(ctx, orderID); err != nil {
		t.Fatalf("pembersihan kedua gagal: %v", err)
	}
}

// Order tanpa baris penumpang adalah jalur 'self' dan order lama: harus
// menghasilkan (nil, nil), bukan error.
func TestPostgresGetReturnsNilForOrderWithoutPassengerRow(t *testing.T) {
	db := openBookedPassengerTestDB(t)
	ctx := context.Background()
	orderID := seedRideOrderForPassenger(t, db)

	repo := NewRideBookedPassengerRepository(db)
	got, err := repo.GetRideBookedPassenger(ctx, orderID)
	if err != nil {
		t.Fatalf("order tanpa data penumpang dianggap error: %v", err)
	}
	if got != nil {
		t.Fatalf("mau nil, dapat %+v", got)
	}
}
