package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"os"
	"sync"
	"testing"

	"tembus/order-service/internal/domain"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// F1: penilaian driver terhadap penumpang disimpan sekali per order, ditolak
// sebagai konflik saat diulang, dan agregatnya dibaca langsung dari tabel.
func TestPassengerRatingRepository(t *testing.T) {
	db := openPassengerRatingTestDB(t)
	ctx := context.Background()
	customerID, driverID := rideSettlementUsers(t, ctx, db)
	repo := NewPostgresRepository(db, db, nil)

	baseline, err := repo.GetPassengerRatingSummary(ctx, customerID)
	if err != nil {
		t.Fatalf("baca agregat awal: %v", err)
	}

	t.Run("simpan sukses", func(t *testing.T) {
		orderID := insertPassengerRatingOrder(t, ctx, db, customerID)
		if err := repo.SavePassengerRating(ctx, orderID, driverID, customerID, 5, "penumpang tepat waktu", []string{"late_at_pickup"}); err != nil {
			t.Fatalf("simpan rating: %v", err)
		}
		var score int
		var tags []string
		if err := db.QueryRowContext(ctx, `SELECT score, tags FROM ride_passenger_rating WHERE order_id = $1`, orderID).Scan(&score, pq.Array(&tags)); err != nil {
			t.Fatalf("baca rating tersimpan: %v", err)
		}
		if score != 5 || len(tags) != 1 || tags[0] != "late_at_pickup" {
			t.Fatalf("rating tersimpan tidak sesuai: score=%d tags=%v", score, tags)
		}
	})

	t.Run("duplikat ditolak", func(t *testing.T) {
		orderID := insertPassengerRatingOrder(t, ctx, db, customerID)
		if err := repo.SavePassengerRating(ctx, orderID, driverID, customerID, 4, "", nil); err != nil {
			t.Fatalf("simpan rating pertama: %v", err)
		}
		err := repo.SavePassengerRating(ctx, orderID, driverID, customerID, 1, "", nil)
		if !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("rating kedua harus ErrConflict, dapat %v", err)
		}
	})

	t.Run("dua insert paralel", func(t *testing.T) {
		orderID := insertPassengerRatingOrder(t, ctx, db, customerID)
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				errs[idx] = repo.SavePassengerRating(ctx, orderID, driverID, customerID, 3+idx, "", nil)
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
				t.Fatalf("error tak terduga dari insert paralel: %v", err)
			}
		}
		if okCount != 1 || conflictCount != 1 {
			t.Fatalf("harus satu sukses dan satu konflik, dapat sukses=%d konflik=%d", okCount, conflictCount)
		}
	})

	t.Run("agregat penumpang", func(t *testing.T) {
		orderA := insertPassengerRatingOrder(t, ctx, db, customerID)
		orderB := insertPassengerRatingOrder(t, ctx, db, customerID)
		if err := repo.SavePassengerRating(ctx, orderA, driverID, customerID, 5, "", nil); err != nil {
			t.Fatalf("simpan rating 5: %v", err)
		}
		if err := repo.SavePassengerRating(ctx, orderB, driverID, customerID, 2, "", nil); err != nil {
			t.Fatalf("simpan rating 2: %v", err)
		}
		summary, err := repo.GetPassengerRatingSummary(ctx, customerID)
		if err != nil {
			t.Fatalf("baca agregat: %v", err)
		}
		wantCount := baseline.Count + 2
		wantAverage := (baseline.Average*float64(baseline.Count) + 7) / float64(wantCount)
		if summary.Count != wantCount {
			t.Fatalf("count harus %d, dapat %d", wantCount, summary.Count)
		}
		if summary.Ratee != domain.RideRaterCustomer || summary.RatedByDir != domain.RideRaterDriver {
			t.Fatalf("arah agregat salah: ratee=%s dir=%s", summary.Ratee, summary.RatedByDir)
		}
		if math.Abs(summary.Average-wantAverage) > 0.0001 {
			t.Fatalf("average harus %.4f, dapat %.4f", wantAverage, summary.Average)
		}
	})
}

// openPassengerRatingTestDB fails hard in CI, where the database is always
// provided, so a missing DSN there is a real misconfiguration and must not be
// skipped away. Outside CI a missing DSN only means "this developer did not
// export one", so the test skips with a clear message instead of turning
// `make test` red on a laptop. The canary stays active exactly where it matters.
func openPassengerRatingTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL wajib diisi untuk test integrasi rating penumpang (CI)")
		}
		t.Skip("skip: TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diisi; test integrasi rating penumpang butuh Postgres, jalankan dengan DSN untuk mengaktifkannya")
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

// insertPassengerRatingOrder membuat order final untuk penumpang pada
// database sungguhan. Status completed membuat trigger lifecycle leg tidak
// menuntut order_legs, yang tidak dibutuhkan test repositori ini.
func insertPassengerRatingOrder(t *testing.T, ctx context.Context, db *sql.DB, customerID string) string {
	t.Helper()
	orderID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO orders
			(id, order_number, customer_id, model, status, pickup_location, pickup_address,
			 dropoff_location, dropoff_address, base_price_idr, total_price_idr, ppn_idr, mdr_idr,
			 service_category)
		VALUES ($1, $2, $3, 'p2p', 'completed',
			ST_SetSRID(ST_MakePoint(106.8, -6.2), 4326), 'pickup passenger rating',
			ST_SetSRID(ST_MakePoint(106.81, -6.21), 4326), 'dropoff passenger rating',
			30000, 30000, 0, 0, 'ride_hailing')`,
		orderID, "ride-rating-"+orderID[:12], customerID); err != nil {
		t.Fatalf("insert order rating: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), `DELETE FROM ride_passenger_rating WHERE order_id = $1`, orderID); err != nil {
			t.Errorf("hapus rating %s: %v", orderID, err)
		}
		if _, err := db.ExecContext(context.Background(), `DELETE FROM orders WHERE id = $1`, orderID); err != nil {
			t.Errorf("hapus order %s: %v", orderID, err)
		}
	})
	return orderID
}
