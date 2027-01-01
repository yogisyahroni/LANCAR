package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"tembus/payment-service/internal/domain"
)

var (
	errWebhookReferenceNotFound  = errors.New("webhook transaction not found")
	errWebhookReferenceAmbiguous = errors.New("webhook reference ambiguous")
)

// resolveWebhookTransaction mencari transaksi yang dimaksud webhook provider.
//
// Webhook hanya menerima reference_id dari Xendit; ia tidak tahu dompet mana
// yang dimaksud. Karena index unik transaksi wallet adalah
// (wallet_id, type, reference_id), satu referensi boleh sah tercatat di lebih
// dari satu dompet — dan referensi top-up bahkan dibentuk dari kunci
// idempotensi yang dikirim klien, sehingga dua pengguna berbeda bisa
// menghasilkan referensi identik.
//
// Callback ini memakai baris yang ditemukan untuk MEMINDAHKAN saldo, jadi
// memilih satu baris secara acak berarti mengkredit atau mengembalikan dana ke
// dompet orang lain. Fungsi ini karena itu menolak memproses referensi ambigu;
// lebih baik webhook gagal dan ditinjau daripada uang masuk ke dompet salah.
func (s *walletService) resolveWebhookTransaction(ctx context.Context, referenceID string) (*domain.WalletTransaction, error) {
	if strings.TrimSpace(referenceID) == "" {
		return nil, errors.New("webhook reference_id is empty")
	}

	candidates, err := s.repo.GetTransactionsByReferenceID(ctx, referenceID)
	if err != nil {
		return nil, fmt.Errorf("lookup transactions for %s: %w", referenceID, err)
	}
	switch len(candidates) {
	case 0:
		return nil, fmt.Errorf("%w: %s", errWebhookReferenceNotFound, referenceID)
	case 1:
		return candidates[0], nil
	default:
		// Jangan menebak. Sebutkan jumlahnya supaya operator bisa menelusuri
		// referensi mana yang bertabrakan, tanpa mencetak isi transaksi.
		return nil, fmt.Errorf("%w: %s tercatat di %d dompet, perlu tinjauan manual", errWebhookReferenceAmbiguous, referenceID, len(candidates))
	}
}

// HandleTopUpCallback handles the webhook from Xendit when an invoice is PAID.
func (s *walletService) HandleTopUpCallback(ctx context.Context, referenceID string) error {
	if s.flagReader != nil {
		flag, err := s.flagReader.GetFlag(ctx, "payment_provider_xendit")
		if err == nil && !flag.IsEnabled {
			return fmt.Errorf("payment gateway is currently disabled by feature flag")
		}
	}

	// 1. Get the original PENDING transaction
	tx, err := s.resolveWebhookTransaction(ctx, referenceID)
	if err != nil {
		return err
	}

	if tx.Type != domain.TypeDeposit {
		return fmt.Errorf("transaction is not a deposit")
	}

	if tx.Status == domain.StatusCompleted {
		// Idempotency: already processed
		return nil
	}

	if tx.Status != domain.StatusPending {
		return fmt.Errorf("transaction is in invalid state: %s", tx.Status)
	}

	// 2. Process deposit securely inside a database transaction
	err = s.repo.WithTx(ctx, func(txCtx context.Context) error {
		// Atomic Balance Update
		wallet, err := s.repo.GetByID(txCtx, tx.WalletID)
		if err != nil {
			return err
		}

		err = s.repo.UpdateBalance(txCtx, wallet.ID, tx.Amount, wallet.Version)
		if err != nil {
			return err
		}

		// Update transaction status
		err = s.repo.UpdateTransactionStatus(txCtx, referenceID, domain.StatusCompleted)
		if err != nil {
			return err
		}

		// Create Ledger Journal
		journal := &domain.LedgerJournal{
			JournalType:    "wallet_topup",
			ReferenceType:  "wallet_transaction",
			ReferenceID:    referenceID,
			IdempotencyKey: fmt.Sprintf("LEDGER-DEP-%s", referenceID),
			Reason:         "Customer wallet topup via Xendit invoice",
			Metadata:       map[string]any{"user_id": wallet.UserID.String(), "wallet_id": wallet.ID.String()},
			CreatedBy:      "system",
			ActorRole:      "system",
		}
		entries := []domain.LedgerEntry{
			{AccountName: "cash_main", DebitIDR: tx.Amount, CreditIDR: 0},
			{AccountName: "customer_wallet_liability", DebitIDR: 0, CreditIDR: tx.Amount},
		}
		if err = s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("failed to write ledger for topup callback: %w", err)
		}

		return nil
	})

	if err == nil {
		slog.InfoContext(ctx, "xendit_topup_completed", "wallet_id", tx.WalletID, "reference_id", referenceID, "amount", tx.Amount)
	}

	return err
}
