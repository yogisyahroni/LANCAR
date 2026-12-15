package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"tembus/order-service/internal/domain"
)

type PostgresRefundRepo struct {
	db     *sqlx.DB
	readDb *sqlx.DB
}

func NewPostgresRefundRepo(db *sqlx.DB, readDb *sqlx.DB) *PostgresRefundRepo {
	if readDb == nil {
		readDb = db // fallback to primary if read replica is not provided
	}
	return &PostgresRefundRepo{db: db, readDb: readDb}
}

func (r *PostgresRefundRepo) CreateRefund(ctx context.Context, record *domain.RefundRecord) error {
	record.ApplyMoneyContract()
	breakdown := record.CancellationFeeBreakdown
	if len(breakdown) == 0 {
		breakdown = json.RawMessage(`{}`)
	}
	query := `
		INSERT INTO refunds (
			id, order_id, user_id, payment_id, currency_code, currency_minor_unit, amount_minor,
			amount_idr, reason, status, refund_percentage, tax_reversal_minor, platform_fee_reversal_minor,
			tax_reversal_idr, platform_fee_reversal_idr, cancellation_policy_version, cancellation_fee_minor,
			cancellation_fee_idr, cancellation_fee_breakdown, ledger_journal_id, tax_rule_version, tax_jurisdiction, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24
		)
	`
	_, err := r.db.ExecContext(ctx, query,
		record.ID, record.OrderID, record.UserID, record.PaymentID, record.Currency, record.CurrencyMinorUnit, record.AmountMinor,
		record.AmountIDR, record.Reason, record.Status, record.RefundPercentage, record.TaxReversalMinor,
		record.PlatformFeeReversalMinor, record.TaxReversalIDR, record.PlatformFeeReversalIDR,
		record.CancellationPolicyVersion, record.CancellationFeeMinor, record.CancellationFeeIDR,
		breakdown, record.LedgerJournalID, record.TaxRuleVersion, record.TaxJurisdiction, record.CreatedAt, record.UpdatedAt,
	)
	return err
}

func (r *PostgresRefundRepo) UpdateRefundStatus(ctx context.Context, id uuid.UUID, status domain.RefundStatus, ref *string, errReason *string) error {
	query := `
		UPDATE refunds 
		SET status = $1, gateway_ref = $2, failure_reason = $3, updated_at = NOW()
		WHERE id = $4
	`
	_, err := r.db.ExecContext(ctx, query, status, ref, errReason, id)
	return err
}

// refundColumns — kolom eksplisit refunds sesuai struct domain.RefundRecord.
// (UAT F8-AN-070: SELECT * gagal "missing destination name payment_id" —
// tabel punya payment_id/user_id/processed_at yang tidak ada di struct.)
//
// Tiga kolom teks di-COALESCE karena kolomnya NULLABLE di database tetapi
// dipetakan ke string polos di Go. Tanpa COALESCE, satu baris refund tanpa
// policy version membuat SELURUH pembacaan gagal dengan
// "converting NULL to string is unsupported" — termasuk refund lain di query
// yang sama. Itu bukan kasus tepi: refund yang dibuat sebelum policy version ada
// memang tidak punya nilai. Kolom yang di Go bertipe *string sengaja TIDAK
// di-COALESCE, karena nilainya bermakna "belum ada" bagi pembaca.
const refundColumns = `id, order_id, currency_code, currency_minor_unit, amount_minor, amount_idr, reason, status, refund_percentage,
	tax_reversal_minor, platform_fee_reversal_minor, tax_reversal_idr, platform_fee_reversal_idr,
	COALESCE(cancellation_policy_version, '') AS cancellation_policy_version,
	cancellation_fee_minor, cancellation_fee_idr, cancellation_fee_breakdown, ledger_journal_id, gateway_ref,
	failure_reason, COALESCE(tax_rule_version, '') AS tax_rule_version,
	COALESCE(tax_jurisdiction, '') AS tax_jurisdiction, created_at, updated_at`

func (r *PostgresRefundRepo) GetRefundsByOrder(ctx context.Context, orderID uuid.UUID) ([]domain.RefundRecord, error) {
	query := `
		SELECT ` + refundColumns + ` FROM refunds 
		WHERE order_id = $1
		ORDER BY created_at ASC
	`
	var records []domain.RefundRecord
	err := r.readDb.SelectContext(ctx, &records, query, orderID)
	return records, err
}

func (r *PostgresRefundRepo) GetPendingRefunds(ctx context.Context) ([]domain.RefundRecord, error) {
	query := `
		SELECT ` + refundColumns + ` FROM refunds 
		WHERE status = 'pending'
		ORDER BY created_at ASC
	`
	var records []domain.RefundRecord
	err := r.readDb.SelectContext(ctx, &records, query)
	return records, err
}

// ClaimPendingRefunds mengambil refund pending dan menandainya processing dalam
// SATU transaksi, memakai baris yang terkunci.
//
// Tiga keputusan yang menentukan benar-tidaknya fungsi ini:
//
//  1. Membaca dari r.db (primary), bukan readDb. Replika bisa tertinggal beberapa
//     detik; membaca status pending dari replika setelah baris itu diklaim akan
//     membuat pemroses lain mengira baris masih tersedia.
//  2. FOR UPDATE SKIP LOCKED — pemroses yang menemukan baris sedang dipegang akan
//     MELEWATINYA, bukan menunggu. Menunggu berarti pemroses kedua mengantre di
//     belakang yang pertama hanya untuk melakukan hal yang sama.
//  3. UPDATE status terjadi di dalam transaksi yang sama dengan penguncian,
//     sehingga tidak ada celah antara "melihat pending" dan "mengklaim".
func (r *PostgresRefundRepo) ClaimPendingRefunds(ctx context.Context, limit int) ([]domain.RefundRecord, error) {
	if limit <= 0 {
		limit = 50
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	// Rollback tanpa syarat aman: setelah Commit, rollback tidak melakukan apa pun.
	defer func() { _ = tx.Rollback() }()

	var claimed []domain.RefundRecord
	if err := tx.SelectContext(ctx, &claimed, `
		SELECT `+refundColumns+` FROM refunds
		 WHERE status = 'pending'
		 ORDER BY created_at ASC
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`, limit); err != nil {
		return nil, err
	}
	if len(claimed) == 0 {
		return nil, nil
	}

	ids := make([]uuid.UUID, 0, len(claimed))
	for _, record := range claimed {
		ids = append(ids, record.ID)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE refunds
		   SET status = $1, updated_at = $2
		 WHERE id = ANY($3)`, domain.RefundStatusProcessing, time.Now().UTC(), ids); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	// Catatan yang dikembalikan mencerminkan status setelah klaim, bukan sebelum.
	for i := range claimed {
		claimed[i].Status = domain.RefundStatusProcessing
	}
	return claimed, nil
}

// RequeueRefund mengembalikan refund yang gagal SEBELUM uang berpindah ke
// pending, supaya dicoba lagi pada putaran berikutnya.
//
// Hanya berlaku untuk status processing: mengembalikan refund yang sudah
// processed akan membuatnya diproses dua kali, dan itu justru bug yang klaim ini
// ada untuk mencegah.
func (r *PostgresRefundRepo) RequeueRefund(ctx context.Context, id uuid.UUID, reason string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE refunds
		   SET status = $1, failure_reason = NULLIF($2, ''), updated_at = $3
		 WHERE id = $4 AND status = $5`,
		domain.RefundStatusPending, reason, time.Now().UTC(), id, domain.RefundStatusProcessing)
	return err
}
