package repository_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/repository"
)

// RH-016 butir 3: metrik sudah menjawab "berapa dan karena apa", tetapi belum
// ada yang menjawab "order yang mana". Tanpa antrean, peninjau harus menggrep
// log dispatcher untuk menemukan order yang subsidinya ditahan — dan tahanan
// yang tidak pernah ditinjau berarti uang pengemudi berhenti tanpa keputusan.
//
// Diuji terhadap Postgres nyata karena yang menentukan di sini adalah filter
// kolom dan pengurutan, bukan logika Go.
func TestListPendingIncentiveHoldsFiltersAndOrders(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("koneksi database: %v", err)
	}
	// t.Cleanup berjalan LIFO, jadi pendaftaran paling awal = eksekusi paling
	// akhir. Dengan `defer`, db tertutup SEBELUM pembersihan baris berjalan.
	t.Cleanup(func() { _ = db.Close() })

	repo := repository.NewPostgresRideDispatchRepo(db, db)
	ctx := context.Background()

	// Snapshot menunjuk orders lewat foreign key, jadi order harus nyata.
	// Customer-nya sendiri menunjuk users, sehingga rantainya dibuat lengkap:
	// pengguna -> order -> snapshot.
	customerID := insertTestUser(t, db, "customer")
	orderA, driverA := insertTestOrder(t, db, customerID, "completed"), uuid.New()
	orderB, driverB := insertTestOrder(t, db, customerID, "completed"), uuid.New()
	orderZero, driverZero := insertTestOrder(t, db, customerID, "completed"), uuid.New()
	now := time.Now().UTC().Truncate(time.Second)

	// Dua tahanan (yang lebih lama harus di atas), satu tanpa tahanan.
	insertSnapshot(t, db, orderA, driverA, 1500, now.Add(-2*time.Hour))
	insertSnapshot(t, db, orderB, driverB, 2500, now.Add(-30*time.Minute))
	insertSnapshot(t, db, orderZero, driverZero, 0, now.Add(-3*time.Hour))
	// Urutan FK: snapshot menunjuk order, order menunjuk user. Galat dilaporkan,
	// tidak ditelan - sisa baris di sini menumpuk dan membuat run berikutnya
	// gagal karena jendela LIMIT antrean terisi data lama.
	t.Cleanup(func() {
		bg := context.Background()
		// driver_offer_snapshots dijaga trg_driver_offer_snapshots_immutable:
		// tabelnya append-only karena ia jejak audit penawaran yang menjadi dasar
		// pembayaran. Penghapusan snapshot uji karena itu DITOLAK (P0001), dan
		// selama snapshot-nya ada, DELETE orders/users ikut ditahan FK. Ini bukan
		// cacat fixture yang bisa dibersihkan - mengikuti preseden
		// fixture_cleanup_test.go:32, keadaan itu dicatat, bukan digagalkan.
		// Galat LAIN tetap dilaporkan agar cacat baru tidak ikut tersembunyi.
		appendOnly := false
		if _, err := db.ExecContext(bg, `DELETE FROM driver_offer_snapshots WHERE order_id = ANY($1)`,
			pq.Array([]uuid.UUID{orderA, orderB, orderZero})); err != nil {
			if strings.Contains(err.Error(), "append-only") {
				appendOnly = true
				t.Logf("cleanup snapshot dilewati: append-only guard memegang jejak audit penawaran (%v)", err)
			} else {
				t.Errorf("cleanup driver_offer_snapshots: %v", err)
			}
		}
		if appendOnly {
			// Snapshot tetap ada, jadi induknya tidak bisa dihapus. Biarkan, dan
			// catat: baris ini sengaja bertahan sebagai jejak audit.
			return
		}
		if _, err := db.ExecContext(bg, `DELETE FROM orders WHERE id = ANY($1)`,
			pq.Array([]uuid.UUID{orderA, orderB, orderZero})); err != nil {
			t.Errorf("cleanup orders: %v", err)
		}
		if _, err := db.ExecContext(bg, `DELETE FROM users WHERE id = $1`, customerID); err != nil {
			t.Errorf("cleanup users: %v", err)
		}
	})

	// Jendela sengaja memakai batas MAKSIMUM repositori, bukan default 50.
	// Antrean membaca seluruh tabel, dan database uji bisa berisi ratusan snapshot
	// dari test lain; dengan jendela 50, dua tahanan milik test ini bisa jatuh di
	// luar jendela dan asersinya gagal hanya karena data lain - bukan karena
	// filter atau pengurutannya salah.
	holds, err := repo.ListPendingIncentiveHolds(ctx, repository.MaxRideIncentiveHoldQueueLimit)
	if err != nil {
		t.Fatalf("ListPendingIncentiveHolds: %v", err)
	}

	// Antrean membaca SELURUH tabel, dan database uji berisi data lain. Karena
	// itu asersinya dibatasi pada order uji ini: memeriksa jumlah total akan
	// gagal hanya karena ada data lain, bukan karena filter-nya salah.
	mine := make([]domain.RideIncentiveHold, 0, 3)
	for _, hold := range holds {
		if hold.OrderID == orderA || hold.OrderID == orderB || hold.OrderID == orderZero {
			mine = append(mine, hold)
		}
	}

	// Hanya dua baris yang punya tahanan; yang tanpa tahanan tidak boleh ikut.
	if len(mine) != 2 {
		t.Fatalf("tahanan milik order uji = %d, want 2 (baris tanpa tahanan tidak boleh ikut)", len(mine))
	}
	// Yang paling lama menunggu harus lebih dulu: peninjau melihat yang paling
	// berisiko duluan.
	if mine[0].OrderID != orderA {
		t.Fatalf("tahanan pertama = %s, want %s (yang paling lama)", mine[0].OrderID, orderA)
	}
	if mine[1].OrderID != orderB {
		t.Fatalf("tahanan kedua = %s, want %s", mine[1].OrderID, orderB)
	}
	if mine[0].HeldIDR != 1500 || mine[1].HeldIDR != 2500 {
		t.Fatalf("nominal tahanan = %d/%d, want 1500/2500", mine[0].HeldIDR, mine[1].HeldIDR)
	}
	// Urutan di dalam hasil penuh juga harus naik: tahanan A (2 jam) mendahului
	// B (30 menit) di mana pun posisinya relatif terhadap data lain.
	aIdx, bIdx := -1, -1
	for i, hold := range holds {
		switch hold.OrderID {
		case orderA:
			aIdx = i
		case orderB:
			bIdx = i
		}
	}
	if aIdx < 0 || bIdx < 0 || aIdx >= bIdx {
		t.Fatalf("urutan tahanan salah: A di %d, B di %d", aIdx, bIdx)
	}

	// Limit dikunci repositori, bukan diteruskan mentah ke SQL: pemanggil yang
	// meminta 10.000 baris tidak sedang salah, tetapi itu cara menarik seluruh
	// tabel lewat endpoint admin.
	clamped, err := repo.ListPendingIncentiveHolds(ctx, 10_000)
	if err != nil {
		t.Fatalf("limit besar: %v", err)
	}
	if len(clamped) > 200 {
		t.Fatalf("limit tidak dikunci: %d baris", len(clamped))
	}
}

// Tanpa tahanan, antrean kosong — bukan error. Dashboard yang kosong adalah
// keadaan normal, bukan kegagalan.
func TestListPendingIncentiveHoldsEmptyIsNotAnError(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("koneksi database: %v", err)
	}
	defer func() { _ = db.Close() }()

	repo := repository.NewPostgresRideDispatchRepo(db, db)
	holds, err := repo.ListPendingIncentiveHolds(context.Background(), -5)
	if err != nil {
		t.Fatalf("limit negatif seharusnya memakai default, bukan error: %v", err)
	}
	if holds == nil {
		t.Fatalf("hasil nil; antrean kosong harus berupa slice kosong agar JSON-nya [] bukan null")
	}
}

func insertSnapshot(t *testing.T, db *sqlx.DB, orderID, driverID uuid.UUID, heldIDR int64, offeredAt time.Time) {
	t.Helper()
	_, err := db.ExecContext(context.Background(), `
		INSERT INTO driver_offer_snapshots (
			order_id, driver_id, offer_seq, dispatch_mode, distance_basis, pickup_distance_m,
			fare_amount_idr, commission_rate_bps, commission_floor_amount_idr, max_subsidy_per_order_idr,
			pickup_incentive_amount_idr, incentive_from_commission_idr, incentive_from_promo_idr,
			incentive_unfunded_idr, funding_source, platform_commission_amount_idr, driver_net_payout_idr,
			pricing_policy_version, status, offered_at, incentive_held_idr
		) VALUES (
			$1, $2, 1, 'STANDARD', 'live_gps_at_offer', 300,
			30000, 2000, 0, 5000,
			0, 0, 0, 0, 'COMMISSION', 6000, 24000,
			1, 'offered', $3, $4
		)`, orderID, driverID, offeredAt, heldIDR)
	if err != nil {
		t.Fatalf("simpan snapshot uji: %v", err)
	}
}

func insertTestUser(t *testing.T, db *sqlx.DB, role string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := db.GetContext(context.Background(), &id, `
		INSERT INTO users (phone_number, full_name, role)
		VALUES ($1, 'Uji Antrean Tahanan', $2) RETURNING id`,
		"+62812"+(uuid.New().String()[:8]), role); err != nil {
		t.Fatalf("simpan pengguna uji: %v", err)
	}
	return id
}

func insertTestOrder(t *testing.T, db *sqlx.DB, customerID uuid.UUID, status string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := db.GetContext(context.Background(), &id, `
		INSERT INTO orders (
			order_number, customer_id, model, status,
			pickup_location, pickup_address, dropoff_location, dropoff_address,
			base_price_idr, total_price_idr, ppn_idr, mdr_idr
		) VALUES (
			'RH' || substr(replace(gen_random_uuid()::text, '-', ''), 1, 20),
			$1, 'ride_hailing', $2,
			ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326)::geography, 'Jl. Uji 1',
			ST_SetSRID(ST_MakePoint(106.9, -6.3), 4326)::geography, 'Jl. Uji 2',
			100000, 100000, 0, 0
		) RETURNING id`, customerID, status); err != nil {
		t.Fatalf("simpan order uji: %v", err)
	}
	return id
}
