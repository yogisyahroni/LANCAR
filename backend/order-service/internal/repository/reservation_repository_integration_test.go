package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"tembus/order-service/internal/domain"
)

// PARITY-2026-009: double booking dijaga partial unique index
// uq_table_reservations_active_slot, bukan pengecekan aplikasi. Dua permintaan
// bersamaan pada (table_id, slot_start) yang sama harus berakhir tepat satu
// sukses dan satu ErrSlotUnavailable. Jalankan dengan
// TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL (session pool).
func TestCreateReservationRejectsConcurrentDoubleBooking(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	var merchantID, branchID string
	if err := db.QueryRowContext(ctx, `
		SELECT merchant_id::text, id::text FROM merchant_branches ORDER BY created_at LIMIT 1`,
	).Scan(&merchantID, &branchID); err != nil {
		t.Skipf("no merchant branch fixture available: %v", err)
	}
	var customerID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM users WHERE role = 'customer' LIMIT 1`).Scan(&customerID); err != nil {
		t.Skipf("no customer fixture available: %v", err)
	}

	tableCode := "PARITY009-" + uuid.NewString()[:8]
	var tableID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO dining_tables (merchant_id, branch_id, table_code, capacity)
		VALUES ($1::uuid, $2::uuid, $3, 4) RETURNING id::text`,
		merchantID, branchID, tableCode).Scan(&tableID); err != nil {
		t.Fatalf("insert dining table fixture: %v", err)
	}
	defer func() {
		db.ExecContext(ctx, `DELETE FROM table_reservations WHERE table_id = $1::uuid`, tableID)
		db.ExecContext(ctx, `DELETE FROM dining_tables WHERE id = $1::uuid`, tableID)
	}()

	repo := NewReservationRepository(db)
	slot := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Hour)
	base := domain.TableReservation{
		MerchantID: merchantID, BranchID: branchID, TableID: tableID,
		CustomerID: customerID, SlotStart: slot, SlotEnd: slot.Add(30 * time.Minute),
		PartySize: 2, Status: domain.ReservationStatusConfirmed,
	}

	start := make(chan struct{})
	results := make([]error, 2)
	created := make([]*domain.TableReservation, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			created[i], results[i] = repo.CreateReservation(context.Background(), base)
		}(i)
	}
	close(start)
	wg.Wait()

	success, conflict := 0, 0
	var winner *domain.TableReservation
	for i, err := range results {
		switch {
		case err == nil:
			success++
			winner = created[i]
		case errors.Is(err, domain.ErrSlotUnavailable):
			conflict++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("harus tepat 1 sukses dan 1 ErrSlotUnavailable, dapat success=%d conflict=%d", success, conflict)
	}

	var rows int
	if err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM table_reservations WHERE table_id = $1::uuid AND slot_start = $2`,
		tableID, slot).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("harus hanya 1 reservasi aktif tersimpan, dapat %d", rows)
	}

	// Pembatalan membebaskan slot: reservasi berikutnya pada slot yang sama
	// harus berhasil, dan status tersimpan harus cancelled dengan cancelled_at.
	cancelled, err := repo.SetReservationStatus(ctx, winner.ID, domain.ReservationStatusCancelled, time.Now().UTC(), "customer berubah rencana")
	if err != nil {
		t.Fatalf("cancel reservation: %v", err)
	}
	if cancelled.Status != domain.ReservationStatusCancelled || cancelled.CancelledAt == nil {
		t.Fatalf("status pembatalan tidak tersimpan: status=%q cancelled_at=%v", cancelled.Status, cancelled.CancelledAt)
	}
	if cancelled.CancelReason == nil || *cancelled.CancelReason != "customer berubah rencana" {
		t.Fatalf("alasan pembatalan tidak tersimpan: %v", cancelled.CancelReason)
	}

	rebooked, err := repo.CreateReservation(ctx, base)
	if err != nil {
		t.Fatalf("slot harus bebas setelah pembatalan: %v", err)
	}

	// No-show memakai fungsi transisi yang sama dan harus mengisi no_show_at.
	noShow, err := repo.SetReservationStatus(ctx, rebooked.ID, domain.ReservationStatusNoShow, time.Now().UTC(), "tamu tidak datang")
	if err != nil {
		t.Fatalf("no-show reservation: %v", err)
	}
	if noShow.Status != domain.ReservationStatusNoShow || noShow.NoShowAt == nil {
		t.Fatalf("status no-show tidak tersimpan: status=%q no_show_at=%v", noShow.Status, noShow.NoShowAt)
	}

	// Reservasi yang sudah final tidak boleh bertransisi lagi.
	if _, err := repo.SetReservationStatus(ctx, rebooked.ID, domain.ReservationStatusCancelled, time.Now().UTC(), "ulang"); !errors.Is(err, domain.ErrReservationInvalidState) {
		t.Fatalf("transisi dari no_show harus ditolak, dapat %v", err)
	}
}
