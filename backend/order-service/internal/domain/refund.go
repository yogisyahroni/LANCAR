package domain

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type RefundStatus string

const (
	RefundStatusPending   RefundStatus = "pending"
	RefundStatusProcessed RefundStatus = "processed"
	RefundStatusFailed    RefundStatus = "failed"
)

type RefundRecord struct {
	ID                        uuid.UUID       `json:"id" db:"id"`
	OrderID                   uuid.UUID       `json:"order_id" db:"order_id"`
	UserID                    *string         `json:"user_id,omitempty" db:"user_id"`
	PaymentID                 *string         `json:"payment_id,omitempty" db:"payment_id"`
	Currency                  string          `json:"currency" db:"currency_code"`
	CurrencyMinorUnit         int             `json:"currency_minor_unit" db:"currency_minor_unit"`
	AmountMinor               int64           `json:"amount_minor" db:"amount_minor"`
	AmountIDR                 int             `json:"amount_idr" db:"amount_idr"`
	Reason                    string          `json:"reason" db:"reason"`
	Status                    RefundStatus    `json:"status" db:"status"`
	RefundPercentage          int             `json:"refund_percentage" db:"refund_percentage"`
	TaxReversalIDR            int64           `json:"tax_reversal_idr" db:"tax_reversal_idr"`
	TaxReversalMinor          int64           `json:"tax_reversal_minor" db:"tax_reversal_minor"`
	PlatformFeeReversalIDR    int64           `json:"platform_fee_reversal_idr" db:"platform_fee_reversal_idr"`
	PlatformFeeReversalMinor  int64           `json:"platform_fee_reversal_minor" db:"platform_fee_reversal_minor"`
	CancellationPolicyVersion string          `json:"cancellation_policy_version,omitempty" db:"cancellation_policy_version"`
	CancellationFeeIDR        int64           `json:"cancellation_fee_idr" db:"cancellation_fee_idr"`
	CancellationFeeMinor      int64           `json:"cancellation_fee_minor" db:"cancellation_fee_minor"`
	CancellationFeeBreakdown  json.RawMessage `json:"cancellation_fee_breakdown,omitempty" db:"cancellation_fee_breakdown"`
	TaxRuleVersion            string          `json:"tax_rule_version,omitempty" db:"tax_rule_version"`
	TaxJurisdiction           string          `json:"tax_jurisdiction,omitempty" db:"tax_jurisdiction"`
	LedgerJournalID           *uuid.UUID      `json:"ledger_journal_id,omitempty" db:"ledger_journal_id"`
	GatewayRef                *string         `json:"gateway_ref,omitempty" db:"gateway_ref"`
	FailureReason             *string         `json:"failure_reason,omitempty" db:"failure_reason"`
	CreatedAt                 time.Time       `json:"created_at" db:"created_at"`
	UpdatedAt                 time.Time       `json:"updated_at" db:"updated_at"`
}

type RefundRepository interface {
	CreateRefund(ctx context.Context, record *RefundRecord) error
	UpdateRefundStatus(ctx context.Context, id uuid.UUID, status RefundStatus, ref *string, errReason *string) error
	GetRefundsByOrder(ctx context.Context, orderID uuid.UUID) ([]RefundRecord, error)
	GetPendingRefunds(ctx context.Context) ([]RefundRecord, error)
	// ClaimPendingRefunds mengambil refund pending dan MENANDAINYA processing
	// dalam satu transaksi, memakai baris yang terkunci.
	//
	// Kenapa klaim, bukan sekadar baca: `GetPendingRefunds` hanya membaca, jadi dua
	// pemroses melihat himpunan yang sama dan keduanya memprosesnya. Uang keluar
	// dua kali untuk satu refund. Locking read + update status dalam satu
	// transaksi membuat hanya satu pemroses yang memiliki satu baris.
	ClaimPendingRefunds(ctx context.Context, limit int) ([]RefundRecord, error)
	// RequeueRefund mengembalikan refund processing ke pending agar dicoba lagi.
	//
	// Dipakai ketika pemrosesan gagal SEBELUM uang berpindah. Refund yang tidak
	// dikembalikan akan tertahan selamanya dalam status processing.
	RequeueRefund(ctx context.Context, id uuid.UUID, reason string) error
}

type RefundGateway interface {
	ProcessRefund(ctx context.Context, orderID string, paymentRef string, amount int, reason string) (string, error)
}

// MoneyRefundGateway is the currency-aware provider extension. Legacy refund
// adapters remain usable for IDR only; non-IDR refunds must not reinterpret a
// minor-unit amount as an IDR integer.
type MoneyRefundGateway interface {
	ProcessRefundMoney(ctx context.Context, orderID string, paymentRef string, amount Money, reason string) (string, error)
}

// RefundOptions — parameter tambahan kalkulasi refund (FB-079).
// OriginalStatus: status order SEBELUM diubah ke cancelled. Wajib dikirim
// dari cancel flow karena order sudah berstatus cancelled saat refund
// diproses — tanpa ini refund selalu dihitung sebagai 100% (bug).
//
// ChargeCancellationFeeTo (FB-082): pihak yang menanggung cancellation fee
// saat order batal:
//   - "" | "customer" (default): platform fee ditahan dari refund customer
//     (perilaku FB-079 — customer cancel di window berbayar).
//   - "merchant": customer refund 100%, fee TIDAK direversal — menjadi
//     piutang merchant (merchant_cancellation_fees) yang dipotong dari
//     settlement berikutnya (perilaku FB-082 — kesalahan merchant).
//   - "none": refund 100% + fee direversal penuh ke customer (platform rugi,
//     dipakai kalau blm ada mekanisme piutang).
type RefundOptions struct {
	OriginalStatus          OrderStatus
	ChargeCancellationFeeTo string
}

// ItemRefundRequest — satu baris item untuk refund partial per item (FB-080).
// Refund dihitung dari snapshot food_order_items (harga beku saat order).
type ItemRefundRequest struct {
	MenuItemID string `json:"menu_item_id" validate:"required"`
	Quantity   int    `json:"quantity" validate:"required,min=1"`
	Reason     string `json:"reason,omitempty"`
}

// RefundItemOptions — opsi tambahan untuk refund partial per item.
type RefundItemOptions struct {
	// IncludeDeliveryFee: true hanya jika kesalahan driver/platform
	// (spec FB-080: ongkir tidak direfund kecuali kesalahan driver/platform).
	IncludeDeliveryFee bool
}

type RefundService interface {
	CalculateAndTriggerRefund(ctx context.Context, orderID uuid.UUID, cancelReason string, opts RefundOptions) (*RefundRecord, error)
	// CalculateItemRefund — refund partial per item food (FB-080):
	// refund = Σ(snapshot item_price × qty), ongkir opsional.
	CalculateItemRefund(ctx context.Context, orderID uuid.UUID, items []ItemRefundRequest, opts RefundItemOptions) (*RefundRecord, error)
	ProcessPendingRefunds(ctx context.Context) error
}

// RefundReconciliationService is separate so existing order/payment callers
// and test doubles do not depend on the internal reconciliation read model.
type RefundReconciliation struct {
	RefundID                uuid.UUID `json:"refund_id"`
	OrderID                 uuid.UUID `json:"order_id"`
	Status                  string    `json:"status"`
	AmountIDR               int       `json:"amount_idr"`
	LedgerJournalPresent    bool      `json:"ledger_journal_present"`
	GatewayReferencePresent bool      `json:"gateway_reference_present"`
	Reconciled              bool      `json:"reconciled"`
	Reason                  string    `json:"reason,omitempty"`
}

type RefundReconciliationService interface {
	ReconcileRefund(ctx context.Context, orderID uuid.UUID, refundID uuid.UUID, expectedAmountIDR *int) (*RefundReconciliation, error)
}
