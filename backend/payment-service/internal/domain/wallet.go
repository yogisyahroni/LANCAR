package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrUATCreditNotWithdrawable = errors.New("saldo kredit UAT hanya untuk pembayaran testing dan tidak dapat ditarik")

// ErrDepositReferenceConflict dikembalikan saat reference_id deposit yang sama
// dipakai ulang dengan nominal atau wallet yang berbeda. Replay identik tetap
// sukses idempoten, tetapi payload berbeda tidak boleh dianggap sukses.
var ErrDepositReferenceConflict = errors.New("reference_id deposit sudah dipakai untuk permintaan yang berbeda")

type TransactionType string
type TransactionStatus string

const (
	TypeDeposit    TransactionType = "DEPOSIT"
	TypeWithdrawal TransactionType = "WITHDRAWAL"
	TypePayment    TransactionType = "PAYMENT"
	TypeRefund     TransactionType = "REFUND"
	TypeAdjustment TransactionType = "ADJUSTMENT"
	TypeTip        TransactionType = "TIP"
	TypeTipRefund  TransactionType = "TIP_REFUND" // FB-083: tip dikembalikan ke customer saat order batal

	StatusPending   TransactionStatus = "PENDING"
	StatusCompleted TransactionStatus = "COMPLETED"
	StatusFailed    TransactionStatus = "FAILED"
	StatusExpired   TransactionStatus = "EXPIRED"
	StatusRejected  TransactionStatus = "REJECTED"
)

// WalletWebhookEvent is a verified provider callback for a wallet top-up. The
// amount and currency come from the provider payload (never the client) and are
// compared against the stored transaction before any balance moves.
type WalletWebhookEvent struct {
	Provider    string
	EventID     string
	ReferenceID string
	RawStatus   string
	Amount      int64
	Currency    string
}

// WalletReconciliationException is a durable anomaly record for an authentic
// provider callback that must not move money: amount/currency mismatch,
// unknown or ambiguous reference, or a contradictory/late terminal transition.
type WalletReconciliationException struct {
	Provider          string
	ProviderReference string
	ExceptionType     string
	ExpectedState     string
	ActualState       string
	ExpectedAmount    *int64
	ActualAmount      *int64
	Currency          string
	Metadata          map[string]any
}

type Wallet struct {
	ID                  uuid.UUID `json:"id" db:"id"`
	UserID              uuid.UUID `json:"user_id" db:"user_id"`
	Balance             int64     `json:"balance" db:"balance"`
	HoldBalance         int64     `json:"hold_balance" db:"hold_balance"`
	HoldMinimumRequired int64     `json:"hold_minimum_required" db:"hold_minimum_required"`
	Currency            string    `json:"currency" db:"currency"`
	Status              string    `json:"status" db:"status"`
	Version             int       `json:"version" db:"version"`
	CreatedAt           time.Time `json:"created_at" db:"created_at"`
	UpdatedAt           time.Time `json:"updated_at" db:"updated_at"`
}

// TopUpSession is the provider-neutral customer contract for starting a
// wallet top-up. The mobile client may use the server-produced invoice URL;
// it must never construct a provider URL from the token itself.
type TopUpSession struct {
	SnapToken   string `json:"snap_token"`
	InvoiceURL  string `json:"invoice_url,omitempty"`
	ReferenceID string `json:"reference_id"`
	Amount      int64  `json:"amount"`
	Fee         int64  `json:"fee"`
	Total       int64  `json:"total"`
}

// AvailableBalance adalah saldo yang benar-benar bisa dipakai/ditarik:
// total balance dikurangi hold (jaminan anti-ghosting yang disimpan).
func (w *Wallet) AvailableBalance() int64 {
	if w.Balance <= w.HoldBalance {
		return 0
	}
	return w.Balance - w.HoldBalance
}

// HoldShortfall adalah kekurangan hold terhadap minimum yang diwajibkan.
// 0 berarti jaminan sudah tercukupi.
func (w *Wallet) HoldShortfall() int64 {
	if w.HoldBalance >= w.HoldMinimumRequired {
		return 0
	}
	return w.HoldMinimumRequired - w.HoldBalance
}

type WalletTransaction struct {
	ID          uuid.UUID         `json:"id" db:"id"`
	WalletID    uuid.UUID         `json:"wallet_id" db:"wallet_id"`
	Type        TransactionType   `json:"type" db:"type"`
	Amount      int64             `json:"amount" db:"amount"`
	Fee         int64             `json:"fee" db:"fee"`
	Status      TransactionStatus `json:"status" db:"status"`
	ReferenceID string            `json:"reference_id" db:"reference_id"`
	Metadata    map[string]any    `json:"metadata" db:"metadata"`
	CreatedAt   time.Time         `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at" db:"updated_at"`
}

type WalletRepository interface {
	GetByUserID(ctx context.Context, userID uuid.UUID) (*Wallet, error)
	GetByID(ctx context.Context, id uuid.UUID) (*Wallet, error)
	Create(ctx context.Context, userID uuid.UUID) (*Wallet, error)
	UpdateBalance(ctx context.Context, walletID uuid.UUID, amount int64, version int) error
	// UpdateHold menambah/mengurangi hold_balance secara atomik dengan optimistic
	// locking (FOOD-BIKE-023/024). amount positif = tambah hold (freeze saldo),
	// negatif = rilis hold (unfreeze). Mengembalikan error jika version tidak cocok.
	UpdateHold(ctx context.Context, walletID uuid.UUID, holdDelta int64, version int) error
	// UpdateHoldMinimum menetapkan hold_minimum_required (jaminan anti-ghosting).
	UpdateHoldMinimum(ctx context.Context, walletID uuid.UUID, minimum int64) error
	CreateTransaction(ctx context.Context, tx *WalletTransaction) error
	GetTransactions(ctx context.Context, walletID uuid.UUID, limit, offset int) ([]*WalletTransaction, error)
	GetTransactionByReferenceID(ctx context.Context, referenceID string) (*WalletTransaction, error)
	// GetTransactionByReferenceIDScoped menjawab "apakah dompet INI sudah menangani
	// referensi ini?" tanpa menebak. Index unik transaksi wallet adalah
	// (wallet_id, type, reference_id), jadi satu reference_id boleh sah muncul di
	// dompet lain — misalnya referensi penalti SOS yang juga dipakai hadiah
	// penolong. Versi tanpa scope mengembalikan baris pertama yang ditemukan dan
	// pemanggil tidak bisa tahu baris itu milik dompet siapa; versi ini menyaring
	// wallet_id sehingga tidak ada tebakan tabel maupun dompet.
	//
	// Tidak ditemukan BUKAN galat: (nil, nil) berarti dompet ini belum pernah
	// menangani referensi tersebut, yang merupakan jawaban normal bagi pemanggil
	// idempoten. Galat hanya dikembalikan bila query gagal.
	GetTransactionByReferenceIDScoped(ctx context.Context, walletID uuid.UUID, referenceID string) (*WalletTransaction, error)
	// GetTransactionsByReferenceID mengembalikan SEMUA baris untuk sebuah
	// referensi, bukan baris pertama yang kebetulan terbaca.
	//
	// Dipakai webhook provider, yang hanya menerima reference_id dan tidak tahu
	// dompetnya. Bila referensi itu ternyata tercatat di lebih dari satu dompet,
	// pemanggil harus menolak memproses — pada callback top-up dan disbursement
	// baris tersebut dipakai untuk memindahkan saldo, jadi memilih satu baris
	// secara acak berarti mengkredit atau mengembalikan dana ke dompet orang lain.
	//
	// Daftar kosong bukan galat: referensi itu belum pernah dicatat.
	GetTransactionsByReferenceID(ctx context.Context, referenceID string) ([]*WalletTransaction, error)
	IsRefundProcessed(ctx context.Context, referenceID string) (bool, error)

	// HasActiveSOS mengecek apakah ada SOS incident aktif (belum resolve) untuk user ini.
	// CEL-NEW #5: SOS Emergency Fund Ghosting
	HasActiveSOS(ctx context.Context, userID uuid.UUID) (bool, error)

	// UpdateTransactionStatus memperbarui status transaksi berdasarkan referenceID.
	// Dipanggil setelah disbursement berhasil (COMPLETED) atau gagal (FAILED).
	UpdateTransactionStatus(ctx context.Context, referenceID string, status TransactionStatus) error

	// TransitionTransactionStatus memindahkan status hanya jika status saat ini
	// sama dengan from. true berarti baris berpindah; false berarti status sudah
	// berubah (misalnya webhook ganda/terlambat) dan pemanggil tidak boleh
	// mengkredit saldo.
	TransitionTransactionStatus(ctx context.Context, referenceID string, from, to TransactionStatus) (bool, error)

	// RecordWebhookEvent menyimpan event_id provider secara atomik. true berarti
	// event baru; false berarti duplikat yang sudah pernah diproses.
	RecordWebhookEvent(ctx context.Context, event WalletWebhookEvent) (bool, error)

	// RecordWalletReconciliationException mencatat callback abnormal yang
	// ditolak permanen ke antrean exception (dedupe per provider, referensi,
	// dan tipe). Tidak mengubah saldo maupun status transaksi.
	RecordWalletReconciliationException(ctx context.Context, exception WalletReconciliationException) error

	// GetWithdrawByIdempotencyKey mengembalikan transaksi WITHDRAWAL yang sudah
	// tercatat untuk idempotency_key ini, atau (nil, nil) bila belum ada.
	// Service memakai hasilnya untuk replay identik vs konflik payload.
	GetWithdrawByIdempotencyKey(ctx context.Context, idempotencyKey string) (*WalletTransaction, error)

	// Universal Idempotency & Reconciliation methods (PAY-001 & PAY-002)
	RecordUniversalIdempotency(ctx context.Context, key string, opType string, reqHash string, respHash string, respPayload []byte) error
	GetUniversalIdempotency(ctx context.Context, key string, opType string) ([]byte, bool, error)
	ReconcileWalletLedger(ctx context.Context, walletID uuid.UUID, walletType string) (*WalletReconciliationResult, error)

	// WithTx runs the given function within a database transaction.
	WithTx(ctx context.Context, fn func(txCtx context.Context) error) error
}

type WalletReconciliationResult struct {
	WalletID         uuid.UUID `json:"wallet_id"`
	WalletType       string    `json:"wallet_type"`
	WalletBalanceIDR int64     `json:"wallet_balance_idr"`
	LedgerSumIDR     int64     `json:"ledger_sum_idr"`
	MismatchIDR      int64     `json:"mismatch_idr"`
	Status           string    `json:"status"` // matched, mismatched, repaired
	ReconciledAt     time.Time `json:"reconciled_at"`
}

type SettingsRepository interface {
	GetSetting(ctx context.Context, key string) (string, error)
	GetFee(ctx context.Context, role string) (int64, error)
}

type WalletService interface {
	GetBalance(ctx context.Context, userID uuid.UUID) (*Wallet, error)
	// CreateTopUp is idempotent per customer-supplied key. The key is scoped to
	// the wallet owner and must be reused when the client retries the same
	// top-up after a network interruption.
	CreateTopUp(ctx context.Context, userID uuid.UUID, amount int64, idempotencyKey string) (TopUpSession, error)
	Deposit(ctx context.Context, userID uuid.UUID, amount int64, referenceID string) error
	// Withdraw menerima WithdrawRequest yang sudah tervalidasi penuh di handler layer.
	// Tidak ada parameter map[string]any yang tidak tervalidasi — zero-trust.
	Withdraw(ctx context.Context, userID uuid.UUID, userRole string, req WithdrawRequest) error
	ProcessPayment(ctx context.Context, userID uuid.UUID, amount int64, orderID string) error
	Refund(ctx context.Context, userID uuid.UUID, amount int64, orderID string) error
	DeductFakeSosPenalty(ctx context.Context, victimID uuid.UUID, amount int64, referenceID string) error
	CreditSosHelperReward(ctx context.Context, helperID uuid.UUID, amount int64, referenceID string) error
	// DeductFromHold memotong saldo dan menahannya ke hold_balance (jaminan
	// anti-ghosting). Gagal jika AvailableBalance < amount (FOOD-BIKE-024).
	DeductFromHold(ctx context.Context, driverID uuid.UUID, amount int64, referenceID string) error
	// AutoRefillHold menggeser saldo dari balance ke hold sampai memenuhi
	// hold_minimum_required — self-funding dari revenue (FOOD-BIKE-024).
	AutoRefillHold(ctx context.Context, driverID uuid.UUID) error
	// SetHoldMinimum menetapkan besar jaminan minimum driver (dipanggil saat
	// driver bergabung ke layanan food atau oleh admin).
	SetHoldMinimum(ctx context.Context, driverID uuid.UUID, minimum int64) error
	// ProcessTip mentransfer tip dari wallet customer ke wallet courier (100%,
	// tanpa fee). Debit customer_wallet_liability → credit courier_payable.
	// Idempotent via referenceID (order_id) — panggilan ulang tidak double-debit.
	ProcessTip(ctx context.Context, customerID uuid.UUID, courierID uuid.UUID, amount int64, referenceID string) error
	// RefundTip membalik ProcessTip saat order dibatalkan (FB-083): debit
	// courier_payable → credit customer_wallet_liability. Idempotent via
	// referenceID (wajib BEDA dari reference tip original).
	RefundTip(ctx context.Context, customerID uuid.UUID, courierID uuid.UUID, amount int64, referenceID string) error
	ReconcileWallet(ctx context.Context, userID uuid.UUID, walletType string) (*WalletReconciliationResult, error)
	HandleTopUpCallback(ctx context.Context, referenceID string) error
	// HandleTopUpWebhook memproses callback top-up dari provider dengan
	// idempotensi per event_id, validasi nominal, dan transisi status atomik.
	HandleTopUpWebhook(ctx context.Context, event WalletWebhookEvent) error
	HandleDisbursementCallback(ctx context.Context, referenceID string, status string) error
}
