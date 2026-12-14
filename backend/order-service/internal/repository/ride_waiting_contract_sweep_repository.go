package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// F5: sapuan auto-cancel kontrak tunggu.
//
// Kontrak tunggu berakhir di `waiting_contract_ends_at`. Setelah kelonggaran
// habis dan penumpang belum naik, perjalanan dibatalkan dengan pembagian yang
// diputuskan pemilik: uang tunggu menjadi milik driver, fare kembali ke
// penumpang.
//
// Dua hal yang membuat sapuan ini berbeda dari sekadar UPDATE:
//
//  1. Uang harus berpindah di transaksi yang SAMA dengan pembatalan. Kalau
//     pembatalan dan kredit wallet terjadi terpisah, kegagalan di antaranya
//     menghasilkan order batal yang driver-nya tidak dibayar — atau lebih buruk,
//     driver dibayar untuk order yang masih berjalan.
//  2. Sapuan harus idempoten. Worker bisa berjalan dua kali, atau dua replika
//     bersamaan; `waiting_cancelled_at IS NULL` di klausa WHERE adalah pagar
//     yang membuat pembatalan kedua tidak menghasilkan kredit kedua.
//
// Driver sengaja diambil lewat JOIN ke order_legs, bukan dari orders: kolom
// driver yang sebenarnya dipakai adalah order_legs.courier_id, sementara
// orders.preferred_courier_id tidak pernah terisi.

// RideWaitingContractSweepCandidate adalah satu order yang kontraknya habis.
type RideWaitingContractSweepCandidate struct {
	OrderID  string
	DriverID string
	// CustomerID wajib ikut: refund harus punya pemilik. Kolom refunds.user_id
	// NOT NULL menegaskan hal yang sama di tingkat database, dan uang yang
	// kembali tanpa tujuan tidak bisa ditelusuri ke siapa pun yang berhak.
	CustomerID     string
	BlockMinutes   int
	PrepaidIDR     int64
	ContractEndsAt time.Time
	FarePrepaidIDR int64
	PolicyVersion  int64
}

// RideWaitingContractSweepResult adalah hasil satu pembatalan.
type RideWaitingContractSweepResult struct {
	OrderID           string
	DriverWaitingIDR  int64
	CustomerRefundIDR int64
	RefundID          uuid.UUID
	CancelledAt       time.Time
}

// FindExpiredRideWaitingContracts mengembalikan order yang kontraknya sudah
// lewat kelonggaran dan belum dibatalkan.
//
// `graceSeconds` diberikan pemanggil, yang membacanya dari konfigurasi. Sapuan
// tidak menyimpan salinan kebijakan sendiri: kalau ia punya salinan, mengubah
// kelonggaran lewat admin tidak akan berlaku untuk order yang sedang berjalan.
func FindExpiredRideWaitingContracts(ctx context.Context, tx *sql.Tx, now time.Time, graceSeconds int, limit int) ([]RideWaitingContractSweepCandidate, error) {
	if graceSeconds < 0 {
		return nil, fmt.Errorf("waiting contract sweep: grace seconds must not be negative")
	}
	if limit <= 0 || limit > 500 {
		// Batas atas menjaga sapuan tidak memegang transaksi panjang yang
		// mengunci banyak baris sekaligus.
		limit = 100
	}
	query := `
		SELECT o.id::text,
		       l.courier_id::text,
		       o.customer_id::text,
		       o.waiting_block_minutes,
		       o.waiting_prepaid_idr,
		       o.waiting_contract_ends_at,
		       o.total_price_idr,
		       o.waiting_policy_version
		  FROM orders o
		  JOIN order_legs l
		    ON l.order_id = o.id
		   AND l.courier_id IS NOT NULL
		 WHERE o.waiting_contract_ends_at IS NOT NULL
		   AND o.waiting_cancelled_at IS NULL
		   AND o.status NOT IN ('completed', 'cancelled', 'failed', 'rejected', 'delivered')
		   AND o.waiting_contract_ends_at
		       + make_interval(secs => $1) <= $2
		 ORDER BY o.waiting_contract_ends_at ASC
		 LIMIT $3
		 FOR UPDATE OF o SKIP LOCKED
	`
	rows, err := tx.QueryContext(ctx, query, graceSeconds, now, limit)
	if err != nil {
		return nil, fmt.Errorf("find expired ride waiting contracts: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var candidates []RideWaitingContractSweepCandidate
	for rows.Next() {
		var c RideWaitingContractSweepCandidate
		if err := rows.Scan(&c.OrderID, &c.DriverID, &c.CustomerID, &c.BlockMinutes, &c.PrepaidIDR,
			&c.ContractEndsAt, &c.FarePrepaidIDR, &c.PolicyVersion); err != nil {
			return nil, fmt.Errorf("scan expired ride waiting contract: %w", err)
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate expired ride waiting contracts: %w", err)
	}
	return candidates, nil
}

// CancelRideWaitingContract membatalkan satu kontrak kedaluwarsa dan memindahkan
// uangnya di dalam transaksi yang sama.
//
// Nilai yang ditulis ke orders bukan sekadar penanda: waiting_forfeited_idr dan
// waiting_refunded_idr adalah catatan permanen pembagian uang, sehingga
// rekonsiliasi tidak perlu menyimpulkan apa pun dari tabel wallet.
func CancelRideWaitingContract(ctx context.Context, tx *sql.Tx, candidate RideWaitingContractSweepCandidate, now time.Time) (RideWaitingContractSweepResult, error) {
	if candidate.PrepaidIDR < 0 || candidate.FarePrepaidIDR < 0 {
		return RideWaitingContractSweepResult{}, fmt.Errorf(
			"waiting contract cancel: amounts must not be negative (prepaid=%d fare=%d)",
			candidate.PrepaidIDR, candidate.FarePrepaidIDR)
	}

	// Penanda pembatalan ditulis lebih dulu dengan syarat yang sama seperti
	// sapuan. Kalau dua worker menyentuh order ini, yang kedua mendapat 0 baris
	// dan berhenti tanpa mengkredit apa pun.
	res, err := tx.ExecContext(ctx, `
		UPDATE orders
		   SET status = 'cancelled',
		       waiting_cancelled_at = $1,
		       waiting_forfeited_idr = $2,
		       waiting_refunded_idr = $3,
		       updated_at = NOW()
		 WHERE id = $4
		   AND waiting_cancelled_at IS NULL
		   AND status NOT IN ('completed', 'cancelled', 'failed', 'rejected', 'delivered')`,
		now, candidate.PrepaidIDR, candidate.FarePrepaidIDR, candidate.OrderID)
	if err != nil {
		return RideWaitingContractSweepResult{}, fmt.Errorf("cancel ride waiting contract: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return RideWaitingContractSweepResult{}, fmt.Errorf("cancel ride waiting contract rows: %w", err)
	}
	if affected == 0 {
		return RideWaitingContractSweepResult{}, fmt.Errorf(
			"waiting contract cancel: order %s already cancelled or finished", candidate.OrderID)
	}

	if candidate.PrepaidIDR > 0 {
		if err := creditDriverForWaitingContract(ctx, tx, candidate); err != nil {
			return RideWaitingContractSweepResult{}, err
		}
	}

	refundID, err := writeWaitingContractRefund(ctx, tx, candidate, now)
	if err != nil {
		return RideWaitingContractSweepResult{}, err
	}

	return RideWaitingContractSweepResult{
		OrderID:           candidate.OrderID,
		DriverWaitingIDR:  candidate.PrepaidIDR,
		CustomerRefundIDR: candidate.FarePrepaidIDR,
		RefundID:          refundID,
		CancelledAt:       now,
	}, nil
}

// creditDriverForWaitingContract mengikuti pola creditRideDriverWallet: kunci
// advisory per driver, buat dompet bila belum ada, lalu tulis mutasi. Polanya
// disamakan dengan sengaja supaya saldo driver punya satu cara penulisan, bukan
// dua yang bisa berbeda pendapat.
func creditDriverForWaitingContract(ctx context.Context, tx *sql.Tx, candidate RideWaitingContractSweepCandidate) error {
	if _, err := tx.ExecContext(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		"ride-wallet:"+candidate.DriverID); err != nil {
		return fmt.Errorf("lock waiting contract driver wallet: %w", err)
	}

	var walletID uuid.UUID
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM courier_wallets
		 WHERE courier_id = $1
		 ORDER BY created_at ASC
		 LIMIT 1
		 FOR UPDATE`, candidate.DriverID).Scan(&walletID)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `
			INSERT INTO courier_wallets (courier_id) VALUES ($1)
			RETURNING id`, candidate.DriverID).Scan(&walletID)
		if err != nil {
			return fmt.Errorf("create waiting contract driver wallet: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("lock waiting contract driver wallet row: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE courier_wallets
		   SET balance = balance + $1, version = version + 1, updated_at = NOW()
		 WHERE id = $2`, candidate.PrepaidIDR, walletID); err != nil {
		return fmt.Errorf("credit waiting contract driver wallet: %w", err)
	}

	metadata, _ := json.Marshal(map[string]any{
		"order_id":      candidate.OrderID,
		"source":        "ride_waiting_contract_forfeited",
		"waiting_block": candidate.BlockMinutes,
		"forfeited_idr": candidate.PrepaidIDR,
	})
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO courier_wallet_transactions (wallet_id, type, amount, fee, status, reference_id, metadata)
		VALUES ($1, 'ADJUSTMENT', $2, 0, 'COMPLETED', $3, $4)`,
		walletID, candidate.PrepaidIDR, "ride-waiting-cancel:"+candidate.OrderID, metadata); err != nil {
		return fmt.Errorf("write waiting contract wallet transaction: %w", err)
	}
	return nil
}

// writeWaitingContractRefund mencatat pengembalian fare ke penumpang.
//
// Uang tunggu yang menjadi milik driver dicatat sebagai CancellationFee karena
// begitulah bentuknya bagi penumpang: bagian dari yang ia bayar yang tidak
// kembali, beserta alasannya.
func writeWaitingContractRefund(ctx context.Context, tx *sql.Tx, candidate RideWaitingContractSweepCandidate, now time.Time) (uuid.UUID, error) {
	refundID := uuid.New()
	breakdown, err := json.Marshal(map[string]any{
		"source":                "ride_waiting_contract_expired",
		"waiting_block":         candidate.BlockMinutes,
		"waiting_forfeited_idr": candidate.PrepaidIDR,
		"fare_refunded_idr":     candidate.FarePrepaidIDR,
		"policy_version":        candidate.PolicyVersion,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("encode waiting contract refund breakdown: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO refunds (
			id, order_id, user_id, currency_code, currency_minor_unit, amount_minor,
			amount_idr, reason, status, refund_percentage, tax_reversal_minor, platform_fee_reversal_minor,
			tax_reversal_idr, platform_fee_reversal_idr, cancellation_policy_version, cancellation_fee_minor,
			cancellation_fee_idr, cancellation_fee_breakdown, created_at, updated_at
		) VALUES (
			$1, $2, $3, 'IDR', 0, $4,
			$4, 'Penumpang tidak datang sampai kontrak tunggu berakhir', 'pending', 100, 0, 0,
			0, 0, $5, $6,
			$6, $7, $8, $8
		)`,
		refundID, candidate.OrderID, candidate.CustomerID, candidate.FarePrepaidIDR,
		fmt.Sprintf("ride-waiting-contract-v%d", candidate.PolicyVersion),
		candidate.PrepaidIDR, breakdown, now); err != nil {
		return uuid.Nil, fmt.Errorf("write waiting contract refund: %w", err)
	}
	return refundID, nil
}
