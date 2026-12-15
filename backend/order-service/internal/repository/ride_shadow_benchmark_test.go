package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// RH-008: biaya tulis tabel shadow pada trafik puncak.
//
// Ini satu-satunya butir RH-008 yang tersisa, dan evidence lama menyebutnya
// "menunggu beban nyata RH-007". Itu terlalu cepat menyerah: biaya per tulis
// bisa diukur langsung terhadap database nyata, dan angka per-tulis itulah yang
// menentukan apakah menulis satu baris shadow per penawaran masih wajar pada
// trafik puncak. Yang tidak bisa diukur di sini adalah beban HTTP penuh (butuh
// seed order, token, dan dispatch hidup) — dan itu tidak diklaim.
//
// Jalankan:
//   TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL=... \
//   go test ./internal/repository -run '^$' -bench BenchmarkRideShadowWrite -benchtime=200x
//
// PERINGATAN yang disengaja: `ride_shadow_records` punya trigger
// trg_ride_shadow_records_immutable yang menolak UPDATE dan DELETE. Baris yang
// ditulis benchmark ini TIDAK BISA dibersihkan. Karena itu jumlahnya dibatasi
// (benchtime kecil) dan setiap baris diberi correlation_id berawalan
// "rh008-benchmark-" supaya pemilik dapat mengenalinya dan, bila perlu,
// memindahkannya secara manual dengan hak istimewa.

func openShadowBenchDB(tb testing.TB) *sql.DB {
	tb.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		tb.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		tb.Fatalf("open db: %v", err)
	}
	if err := db.Ping(); err != nil {
		tb.Fatalf("ping db: %v", err)
	}
	tb.Cleanup(func() { _ = db.Close() })
	return db
}

func shadowBenchRecord(orderID uuid.UUID) domain.ShadowRecord {
	delta := int64(0)
	incentiveDelta := int64(0)
	feeDelta := int64(0)
	// LiveDispatchMode/ShadowDispatchMode bertipe *domain.DispatchMode
	// (CHAINED/THRESHOLD_PICKUP/STANDARD), bukan ShadowMode. Dua tipe berbeda
	// untuk dua hal berbeda: ShadowMode menyatakan pipeline mana, DispatchMode
	// menyatakan algoritma yang dipakai pipeline itu.
	dispatchMode := domain.DispatchModeStandard
	return domain.ShadowRecord{
		ID:                  uuid.New(),
		Mode:                domain.ShadowModeDispatch,
		Status:              domain.ShadowStatusRecorded,
		OrderID:             orderID,
		OfferSeq:            1,
		LiveDispatchMode:    &dispatchMode,
		ShadowDispatchMode:  &dispatchMode,
		PayoutDeltaIDR:      &delta,
		IncentiveDeltaIDR:   &incentiveDelta,
		PlatformFeeDeltaIDR: &feeDelta,
		PolicyVersion:       1,
		TariffBandID:        "rh008-benchmark-band",
		Reason:              "rh008 benchmark write",
		CorrelationID:       "rh008-benchmark-" + orderID.String(),
		RecordedAt:          time.Now().UTC(),
	}
}

// BenchmarkRideShadowWrite mengukur biaya satu INSERT shadow ke database nyata.
func BenchmarkRideShadowWrite(b *testing.B) {
	db := openShadowBenchDB(b)
	repo := NewPostgresRideShadowRepository(db)
	ctx := context.Background()
	orderID := uuid.New()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		record := shadowBenchRecord(orderID)
		if err := repo.RecordShadow(ctx, record); err != nil {
			b.Fatalf("RecordShadow gagal pada iterasi %d: %v", i, err)
		}
	}
	b.StopTimer()

	// Laporkan berapa baris yang tertinggal permanen, supaya angka kinerja ini
	// tidak dibaca tanpa konsekuensinya.
	var leftover int
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM ride_shadow_records WHERE correlation_id LIKE 'rh008-benchmark-%'`).Scan(&leftover); err != nil {
		b.Fatalf("hitung baris benchmark: %v", err)
	}
	b.ReportMetric(float64(leftover), "leftover_rows")
}
