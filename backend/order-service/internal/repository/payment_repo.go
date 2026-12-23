package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"tembus/order-service/internal/domain"
)

type PostgresPaymentRepo struct {
	db *sqlx.DB
}

func sha256Hex(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

func (r *PostgresPaymentRepo) InsertWebhookAuditEvent(
	ctx context.Context,
	providerName string,
	providerEventID string,
	providerReference string,
	eventType string,
	payload []byte,
	signature string,
	verificationStatus string,
	processingStatus string,
	errorCode *string,
) (string, bool, error) {
	query := `
		INSERT INTO webhook_audit_events (
			provider_name,
			provider_event_id,
			provider_reference,
			event_type,
			payload_hash,
			signature_hash,
			verification_status,
			processing_status,
			raw_payload,
			error_code
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10)
		ON CONFLICT (provider_name, provider_event_id) WHERE provider_event_id IS NOT NULL AND verification_status = 'valid'
		DO NOTHING
		RETURNING id`

	var id string
	err := r.db.QueryRowContext(
		ctx,
		query,
		providerName,
		nullIfEmpty(providerEventID),
		nullIfEmpty(providerReference),
		nullIfEmpty(eventType),
		sha256Hex(payload),
		nullIfEmpty(sha256Hex([]byte(signature))),
		verificationStatus,
		processingStatus,
		string(payload),
		errorCode,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", true, nil
	}
	if err != nil {
		return "", false, err
	}
	return id, false, nil
}

func (r *PostgresPaymentRepo) UpdateWebhookAuditEvent(ctx context.Context, id string, processingStatus string, errorCode *string) error {
	if id == "" {
		return nil
	}
	_, err := r.db.ExecContext(
		ctx,
		`UPDATE webhook_audit_events
		 SET processing_status = $2,
		     processed_at = CASE WHEN $2 IN ('processed', 'ignored', 'duplicate', 'failed') THEN NOW() ELSE processed_at END,
		     error_code = COALESCE($3, error_code)
		 WHERE id = $1`,
		id,
		processingStatus,
		errorCode,
	)
	return err
}

func nullIfEmpty(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func NewPostgresPaymentRepo(db *sqlx.DB) *PostgresPaymentRepo {
	return &PostgresPaymentRepo{db: db}
}

func (r *PostgresPaymentRepo) Create(ctx context.Context, p *domain.Payment) error {
	p.ApplyMoneyContract()
	query := `
		INSERT INTO payments (
			id, order_id, payment_number, provider, method, status, purpose, service_adjustment_id,
			currency_code, currency_minor_unit, amount_minor, mdr_amount_minor, ppn_amount_minor,
			weather_reserve_minor, insurance_reserve_minor, net_operational_minor,
			amount_idr, mdr_amount_idr, ppn_amount_idr, weather_reserve_idr,
			insurance_reserve_idr, net_operational_idr, provider_reference,
			qr_code_url, qr_code_string, expires_at, created_at, updated_at,
			tax_rule_code, ppn_rate_effective_pct, ppn_rate_statutory_pct, dpp_idr,
			tax_invoice_required, tax_invoice_status, tax_rule_version, tax_jurisdiction
		) VALUES (
			:id, :order_id, :payment_number, :provider, :method, :status, COALESCE(NULLIF(:purpose, ''), 'order'), :service_adjustment_id,
			:currency, :currency_minor_unit, :amount_minor, :mdr_amount_minor, :ppn_amount_minor,
			:weather_reserve_minor, :insurance_reserve_minor, :net_operational_minor,
			:amount_idr, :mdr_amount_idr, :ppn_amount_idr, :weather_reserve_idr,
			:insurance_reserve_idr, :net_operational_idr, :provider_reference,
			:qr_code_url, :qr_code_string, :expires_at, :created_at, :updated_at,
			:tax_rule_code, :ppn_rate_effective_pct, :ppn_rate_statutory_pct, :dpp_idr,
			:tax_invoice_required, :tax_invoice_status, :tax_rule_version, :tax_jurisdiction
		)
	`
	_, err := r.db.NamedExecContext(ctx, query, p)
	if err != nil {
		return err
	}
	return nil
}

// paymentColumns — SELECT kolom eksplisit payments dengan COALESCE untuk
// kolom nullable yang di-scan ke tipe non-pointer di domain.Payment.
// (UAT F8-AN-070: SELECT * gagal "converting NULL to float64" dkk.)
const paymentColumns = `id, order_id, payment_number, provider, method, status, purpose, service_adjustment_id,
	currency_code, currency_minor_unit, amount_minor, mdr_amount_minor, ppn_amount_minor,
	weather_reserve_minor, insurance_reserve_minor, net_operational_minor, amount_idr,
	mdr_amount_idr, ppn_amount_idr, weather_reserve_idr, COALESCE(insurance_reserve_idr, 0) AS insurance_reserve_idr,
	net_operational_idr, provider_reference, qr_code_url, qr_code_string,
	COALESCE(webhook_payload, '{}'::jsonb) AS webhook_payload, expires_at, paid_at, created_at, updated_at,
	snap_token, redirect_url, client_key, snap_js_url, batch_id,
	provider_verified_at, tax_rule_code, COALESCE(ppn_rate_effective_pct, 0) AS ppn_rate_effective_pct,
	COALESCE(ppn_rate_statutory_pct, 0) AS ppn_rate_statutory_pct,
	COALESCE(dpp_idr, 0) AS dpp_idr, COALESCE(tax_invoice_required, false) AS tax_invoice_required, tax_invoice_status,
	tax_rule_version, tax_jurisdiction`

func (r *PostgresPaymentRepo) GetByID(ctx context.Context, id string) (*domain.Payment, error) {
	var p domain.Payment
	err := r.db.GetContext(ctx, &p, "SELECT "+paymentColumns+" FROM payments WHERE id = $1", id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *PostgresPaymentRepo) GetByOrderID(ctx context.Context, orderID string) (*domain.Payment, error) {
	var p domain.Payment
	err := r.db.GetContext(ctx, &p, "SELECT "+paymentColumns+" FROM payments WHERE order_id = $1 AND purpose = 'order' ORDER BY created_at DESC LIMIT 1", orderID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *PostgresPaymentRepo) GetByPaymentNumber(ctx context.Context, paymentNumber string) (*domain.Payment, error) {
	var p domain.Payment
	err := r.db.GetContext(ctx, &p, "SELECT "+paymentColumns+" FROM payments WHERE payment_number = $1", paymentNumber)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *PostgresPaymentRepo) UpdateStatus(ctx context.Context, id string, status domain.PaymentStatus, paidAt *time.Time, providerRef *string, webhookPayload []byte) error {
	query := `
		UPDATE payments
		SET status = $1, paid_at = $2, provider_reference = COALESCE($3, provider_reference), webhook_payload = $4, updated_at = $5
		WHERE id = $6
	`
	res, err := r.db.ExecContext(ctx, query, status, paidAt, providerRef, webhookPayload, time.Now(), id)
	if err != nil {
		return err
	}

	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return domain.ErrNotFound
	}

	return nil
}

// ApplyVerifiedPayment serializes a signed provider event with the order row.
// The caller must verify signature, amount, fraud status and transaction identity.
func (r *PostgresPaymentRepo) ApplyVerifiedPayment(ctx context.Context, notice domain.VerifiedPaymentUpdate) (*domain.Payment, error) {
	if notice.PaymentID == "" || notice.PaymentNumber == "" || notice.ProviderReference == "" || (notice.AmountIDR <= 0 && notice.AmountMinor <= 0) || len(notice.Payload) == 0 {
		return nil, fmt.Errorf("invalid verified payment notice")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var orderID string
	if err = tx.GetContext(ctx, &orderID, `SELECT o.id::text FROM orders o JOIN payments p ON p.order_id=o.id WHERE p.id=$1 FOR UPDATE OF o`, notice.PaymentID); err != nil {
		return nil, err
	}
	var p domain.Payment
	if err = tx.GetContext(ctx, &p, `SELECT `+paymentColumns+` FROM payments WHERE id=$1 FOR UPDATE`, notice.PaymentID); err != nil {
		return nil, err
	}
	if notice.Currency == "" {
		notice.Currency = p.Currency
	}
	if notice.AmountMinor == 0 {
		notice.AmountMinor = notice.AmountIDR
	}
	if p.OrderID != orderID || p.Purpose != "order" || p.PaymentNumber != notice.PaymentNumber ||
		(p.Currency != "" && p.Currency != notice.Currency) ||
		((p.AmountMinor != 0 && p.AmountMinor != notice.AmountMinor) || (p.AmountMinor == 0 && int64(p.AmountIDR) != notice.AmountIDR)) ||
		(p.ProviderReference != nil && *p.ProviderReference != notice.ProviderReference) {
		return nil, fmt.Errorf("payment provider identity or amount mismatch")
	}
	if p.Status == domain.PaymentStatusPaid || p.Status == domain.PaymentStatusSettled {
		if notice.Status != domain.PaymentStatusPaid {
			return nil, fmt.Errorf("paid payment requires an explicit refund or reversal")
		}
		if p.ProviderVerifiedAt != nil {
			if err = tx.Commit(); err != nil {
				return nil, err
			}
			return &p, nil
		}
		if p.ProviderVerifiedAt == nil {
			if notice.Status != domain.PaymentStatusPaid {
				return nil, fmt.Errorf("paid payment requires a verified paid notice")
			}
			if _, err = tx.ExecContext(ctx, `UPDATE payments SET provider_verified_at=NOW(),webhook_payload=$2::jsonb WHERE id=$1`, p.ID, string(notice.Payload)); err != nil {
				return nil, err
			}
			now := time.Now().UTC()
			p.ProviderVerifiedAt = &now
		}
		if err = tx.Commit(); err != nil {
			return nil, err
		}
		return &p, nil
	}
	if err = domain.ValidatePaymentTransition(p.Status, notice.Status); err != nil {
		return nil, err
	}
	var paidAt any
	if notice.Status == domain.PaymentStatusPaid {
		paidAt = time.Now().UTC()
	}
	if _, err = tx.ExecContext(ctx, `UPDATE payments SET status=$2,paid_at=$3,provider_reference=$4,webhook_payload=$5::jsonb,provider_verified_at=NOW(),updated_at=NOW() WHERE id=$1`, p.ID, notice.Status, paidAt, notice.ProviderReference, string(notice.Payload)); err != nil {
		return nil, err
	}
	p.Status = notice.Status
	p.ProviderReference = &notice.ProviderReference
	p.WebhookPayload = append([]byte(nil), notice.Payload...)
	verifiedAt := time.Now().UTC()
	p.ProviderVerifiedAt = &verifiedAt
	if t, ok := paidAt.(time.Time); ok {
		p.PaidAt = &t
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &p, nil
}
