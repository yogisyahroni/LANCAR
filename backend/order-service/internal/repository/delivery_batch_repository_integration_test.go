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
	"tembus/pkg/testdb"
)

// PARITY-2026-003: jalur persistensi dibuktikan langsung ke schema nyata,
// termasuk transaksi attach, isolasi pembatalan, dan rekonsiliasi biaya.
// Jalankan dengan TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL (session pool).
func TestDeliveryBatchRepositoryLifecycleAgainstLiveSchema(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	// PENTING: jangan pakai `defer db.Close()`. defer berjalan saat fungsi test
	// selesai, yaitu SEBELUM t.Cleanup - jadi setiap pembersihan baris mengenai
	// database yang sudah tertutup ("sql: database is closed") dan, karena
	// galatnya dulu ditelan, kegagalannya tidak pernah terlihat. Akibatnya
	// fixture meninggalkan baris yang membuat run kedua merah pada
	// delivery_batch_orders_order_id_key. t.Cleanup berjalan LIFO, jadi
	// pendaftaran paling awal = eksekusi paling akhir.
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	var customerID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users WHERE role = 'customer' LIMIT 1`).Scan(&customerID); err != nil {
		t.Skipf("no customer fixture available: %v", err)
	}

	orderIDs := []string{}
	// LEG-2026-001: the lifecycle invariant requires every non-terminal order
	// to own leg 1, so the fixture inserts the leg in the same statement as the
	// order (a data-modifying CTE keeps the pair atomic).
	insert := func(lat, lng float64, cost int64) string {
		var id string
		if err := db.QueryRowContext(ctx, `
			WITH new_order AS (
				INSERT INTO orders (
					order_number, customer_id, model, status,
					pickup_location, pickup_address, dropoff_location, dropoff_address,
					base_price_idr, base_price_minor, total_price_idr, total_price_minor, ppn_idr, mdr_idr,
					currency_code, currency_minor_unit, pickup_city,
					weight, length, width, height, courier_payout_estimate_idr,
					created_at, updated_at
				) VALUES (
					$1, $2::uuid, 'p2p', 'searching',
					ST_SetSRID(ST_MakePoint($3, $4), 4326)::geography, 'pickup',
					ST_SetSRID(ST_MakePoint($5, $6), 4326)::geography, 'dropoff',
					$7, $7, $7, $7, 0, 0,
					'IDR', 0, 'Jakarta Pusat',
					2, 20, 20, 20, 0,
					NOW(), NOW()
				) RETURNING id
			)
			INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)
			SELECT id, 1, 'searching', 0 FROM new_order
			RETURNING order_id::text`,
			"p3-"+uuid.NewString()[:12], customerID, lng, lat, lng+0.005, lat-0.005, cost,
		).Scan(&id); err != nil {
			t.Fatalf("insert fixture order: %v", err)
		}
		orderIDs = append(orderIDs, id)
		return id
	}

	first := insert(-6.180, 106.820, 12000)
	second := insert(-6.182, 106.822, 15000)
	// Pembersihan ini dulu membuang nilai galatnya, sehingga sisa baris
	// delivery_batch_orders baru terlihat pada run berikutnya sebagai duplicate
	// key pada delivery_batch_orders_order_id_key. Sekarang setiap kegagalan
	// dilaporkan pada run yang menyebabkannya.
	defer func() {
		for _, id := range orderIDs {
			testdb.Cleanup(t, db, testdb.Step{
				Desc:  "hapus delivery_batch_orders (order)",
				Query: `DELETE FROM delivery_batch_orders WHERE order_id = $1::uuid`,
				Args:  []any{id},
			})
			deleteFixtureOrderCascade(t, db, id)
		}
	}()

	repo := NewPostgresRepository(db, db, nil)

	snapshots, err := repo.ListDeliveryBatchCandidates(ctx, 500)
	if err != nil {
		t.Fatalf("ListDeliveryBatchCandidates: %v", err)
	}
	byID := map[string]*domain.DeliveryBatchOrderSnapshot{}
	for _, s := range snapshots {
		byID[s.OrderID] = s
	}
	firstSnap, secondSnap := byID[first], byID[second]
	if firstSnap == nil || secondSnap == nil {
		t.Fatalf("fixture orders missing from candidates (found %d)", len(snapshots))
	}
	for _, s := range []*domain.DeliveryBatchOrderSnapshot{firstSnap, secondSnap} {
		if s.CourierCostMinor <= 0 {
			t.Fatalf("cost basis must be positive, got %d for %s", s.CourierCostMinor, s.OrderID)
		}
		if s.MarketKey != "jakarta pusat" {
			t.Fatalf("unexpected market key %q", s.MarketKey)
		}
	}

	cfg, _ := domain.DefaultDeliveryBatchConfig().Normalize()
	now := time.Now()
	seed := domain.DeliveryBatchCandidate{
		OrderID: first, Vertical: domain.DeliveryBatchVertical("p2p", ""),
		MarketKey: firstSnap.MarketKey, Currency: "IDR",
		PickupLat: firstSnap.PickupLat, PickupLng: firstSnap.PickupLng,
		DropoffLat: firstSnap.DropoffLat, DropoffLng: firstSnap.DropoffLng,
		WeightKG: firstSnap.WeightKG, VolumeM3: firstSnap.VolumeM3,
		SLADeadline: now.Add(45 * time.Minute), CourierCostMinor: firstSnap.CourierCostMinor,
	}
	rest := domain.DeliveryBatchCandidate{
		OrderID: second, Vertical: domain.DeliveryBatchVertical("p2p", ""),
		MarketKey: secondSnap.MarketKey, Currency: "IDR",
		PickupLat: secondSnap.PickupLat, PickupLng: secondSnap.PickupLng,
		DropoffLat: secondSnap.DropoffLat, DropoffLng: secondSnap.DropoffLng,
		WeightKG: secondSnap.WeightKG, VolumeM3: secondSnap.VolumeM3,
		SLADeadline: now.Add(45 * time.Minute), CourierCostMinor: secondSnap.CourierCostMinor,
	}
	plan, ok := domain.TryFormDeliveryBatch(seed, []domain.DeliveryBatchCandidate{rest}, cfg, now)
	if !ok {
		t.Fatal("expected the two fixture orders to form a batch")
	}

	batchID, err := repo.CreateDeliveryBatch(ctx, plan)
	if err != nil {
		t.Fatalf("CreateDeliveryBatch: %v", err)
	}

	var attached int
	for _, id := range orderIDs {
		var count int
		if err := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM orders WHERE id = $1::uuid AND batch_id = $2::uuid`, id, batchID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		attached += count
	}
	if attached != 2 {
		t.Fatalf("want 2 orders attached, got %d", attached)
	}

	var headerCount int
	var headerCost int64
	if err := db.QueryRowContext(ctx,
		`SELECT order_count, total_courier_cost_minor FROM delivery_batches WHERE id = $1::uuid`,
		batchID).Scan(&headerCount, &headerCost); err != nil {
		t.Fatal(err)
	}
	if headerCount != 2 || headerCost != firstSnap.CourierCostMinor+secondSnap.CourierCostMinor {
		t.Fatalf("header mismatch: count=%d cost=%d want %d", headerCount, headerCost, firstSnap.CourierCostMinor+secondSnap.CourierCostMinor)
	}

	// Second worker must not be able to steal the same orders.
	if _, err := repo.CreateDeliveryBatch(ctx, plan); err == nil {
		t.Fatal("expected re-attaching already batched orders to fail")
	}

	// Cancel one order: only that membership is detached, totals stay exact.
	if _, err := db.ExecContext(ctx, `UPDATE orders SET status = 'cancelled', updated_at = NOW() WHERE id = $1::uuid`, second); err != nil {
		t.Fatal(err)
	}
	refs, err := repo.ListReleasableDeliveryBatchOrders(ctx)
	if err != nil {
		t.Fatalf("ListReleasableDeliveryBatchOrders: %v", err)
	}
	found := false
	for _, ref := range refs {
		if ref.OrderID == second && ref.BatchID == batchID {
			found = true
		}
	}
	if !found {
		t.Fatalf("cancelled order %s not listed as releasable", second)
	}
	if err := repo.ReconcileDeliveryBatchOrder(ctx, batchID, second); err != nil {
		t.Fatalf("ReconcileDeliveryBatchOrder: %v", err)
	}

	var detached bool
	var remainingBatch sql.NullString
	if err := db.QueryRowContext(ctx,
		`SELECT detached_at IS NOT NULL FROM delivery_batch_orders WHERE order_id = $1::uuid`, second).Scan(&detached); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx,
		`SELECT batch_id::text FROM orders WHERE id = $1::uuid`, second).Scan(&remainingBatch); err != nil {
		t.Fatal(err)
	}
	if !detached || remainingBatch.Valid {
		t.Fatalf("cancelled order must be detached and released: detached=%v batch=%v", detached, remainingBatch)
	}
	if err := db.QueryRowContext(ctx,
		`SELECT order_count, total_courier_cost_minor FROM delivery_batches WHERE id = $1::uuid`,
		batchID).Scan(&headerCount, &headerCost); err != nil {
		t.Fatal(err)
	}
	if headerCount != 1 || headerCost != firstSnap.CourierCostMinor {
		t.Fatalf("after detach want count=1 cost=%d, got count=%d cost=%d", firstSnap.CourierCostMinor, headerCount, headerCost)
	}

	// Last member leaving cancels the empty batch.
	if _, err := db.ExecContext(ctx, `UPDATE orders SET status = 'no_courier_found', updated_at = NOW() WHERE id = $1::uuid`, first); err != nil {
		t.Fatal(err)
	}
	if err := repo.ReconcileDeliveryBatchOrder(ctx, batchID, first); err != nil {
		t.Fatalf("ReconcileDeliveryBatchOrder (last member): %v", err)
	}
	var status string
	if err := db.QueryRowContext(ctx,
		`SELECT status FROM delivery_batches WHERE id = $1::uuid`, batchID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "cancelled" {
		t.Fatalf("empty batch must be cancelled, got %q", status)
	}

	// urutan FK: anggota batch dulu, lalu batch-nya.
	testdb.Cleanup(t, db,
		testdb.Step{Desc: "hapus delivery_batch_orders (batch)", Query: `DELETE FROM delivery_batch_orders WHERE batch_id = $1::uuid`, Args: []any{batchID}},
		testdb.Step{Desc: "hapus delivery_batches", Query: `DELETE FROM delivery_batches WHERE id = $1::uuid`, Args: []any{batchID}},
	)
}
