package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
	"tembus/payment-service/internal/featureflags"
)

type webhookTestRepo struct {
	domain.WalletRepository

	txs          map[string]*domain.WalletTransaction
	wallets      map[uuid.UUID]*domain.Wallet
	events       map[string]bool
	exceptions   []domain.WalletReconciliationException
	exceptionErr error
	credits      int
	transitions  int
	rollback     bool
}

func newWebhookTestRepo(amount, fee int64) (*webhookTestRepo, *domain.WalletTransaction) {
	walletID := uuid.New()
	tx := &domain.WalletTransaction{
		ID:          uuid.New(),
		WalletID:    walletID,
		Type:        domain.TypeDeposit,
		Amount:      amount,
		Fee:         fee,
		Status:      domain.StatusPending,
		ReferenceID: "TOPUP-ref-1",
	}
	return &webhookTestRepo{
		txs:     map[string]*domain.WalletTransaction{tx.ReferenceID: tx},
		wallets: map[uuid.UUID]*domain.Wallet{walletID: {ID: walletID, UserID: uuid.New(), Currency: "IDR", Balance: 0, Version: 1}},
		events:  map[string]bool{},
	}, tx
}

func (r *webhookTestRepo) WithTx(ctx context.Context, fn func(context.Context) error) error {
	if err := fn(ctx); err != nil {
		r.rollback = true
		return err
	}
	return nil
}

func (r *webhookTestRepo) GetTransactionsByReferenceID(_ context.Context, ref string) ([]*domain.WalletTransaction, error) {
	out := []*domain.WalletTransaction{}
	for _, tx := range r.txs {
		if tx.ReferenceID == ref {
			out = append(out, tx)
		}
	}
	return out, nil
}

func (r *webhookTestRepo) RecordWebhookEvent(_ context.Context, event domain.WalletWebhookEvent) (bool, error) {
	key := event.Provider + "|" + event.EventID
	if r.events[key] {
		return false, nil
	}
	r.events[key] = true
	return true, nil
}

func (r *webhookTestRepo) RecordWalletReconciliationException(_ context.Context, exception domain.WalletReconciliationException) error {
	if r.exceptionErr != nil {
		return r.exceptionErr
	}
	r.exceptions = append(r.exceptions, exception)
	return nil
}

func (r *webhookTestRepo) TransitionTransactionStatus(_ context.Context, ref string, from, to domain.TransactionStatus) (bool, error) {
	tx := r.txs[ref]
	if tx == nil || tx.Status != from {
		return false, nil
	}
	tx.Status = to
	r.transitions++
	return true, nil
}

func (r *webhookTestRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Wallet, error) {
	return r.wallets[id], nil
}

func (r *webhookTestRepo) UpdateBalance(_ context.Context, walletID uuid.UUID, amount int64, version int) error {
	wallet := r.wallets[walletID]
	if wallet.Version != version {
		return errors.New("version mismatch")
	}
	wallet.Balance += amount
	wallet.Version++
	r.credits++
	return nil
}

type webhookTestLedger struct {
	domain.FinanceLedgerRepository
	journals []*domain.LedgerJournal
	entries  [][]domain.LedgerEntry
}

func (l *webhookTestLedger) CreateJournalWithEntries(_ context.Context, journal *domain.LedgerJournal, entries []domain.LedgerEntry) error {
	var debit, credit int64
	for _, entry := range entries {
		debit += entry.DebitIDR
		credit += entry.CreditIDR
	}
	if debit != credit {
		return domain.ErrLedgerUnbalanced
	}
	l.journals = append(l.journals, journal)
	l.entries = append(l.entries, entries)
	return nil
}

func dokuSuccessEvent(ref string) domain.WalletWebhookEvent {
	return domain.WalletWebhookEvent{
		Provider:    "doku",
		EventID:     "evt-1",
		ReferenceID: ref,
		RawStatus:   "SUCCESS",
		Amount:      51_000,
		Currency:    "IDR",
	}
}

func TestTopUpWebhookSuccessCreditsOnceAndBalancesLedger(t *testing.T) {
	repo, tx := newWebhookTestRepo(50_000, 1_000)
	ledger := &webhookTestLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil)

	if err := svc.HandleTopUpWebhook(context.Background(), dokuSuccessEvent(tx.ReferenceID)); err != nil {
		t.Fatalf("valid top-up webhook rejected: %v", err)
	}
	wallet := repo.wallets[tx.WalletID]
	if wallet.Balance != 50_000 || repo.credits != 1 || len(ledger.journals) != 1 {
		t.Fatalf("balance=%d credits=%d journals=%d, want one 50000 credit", wallet.Balance, repo.credits, len(ledger.journals))
	}
	if tx.Status != domain.StatusCompleted {
		t.Fatalf("status=%s, want COMPLETED", tx.Status)
	}
	journal := ledger.journals[0]
	if journal.IdempotencyKey != "LEDGER-DEP-"+tx.ReferenceID {
		t.Fatalf("journal idempotency key=%q", journal.IdempotencyKey)
	}
	entries := ledger.entries[0]
	var debit, credit int64
	for _, entry := range entries {
		debit += entry.DebitIDR
		credit += entry.CreditIDR
	}
	if debit != 51_000 || credit != 51_000 {
		t.Fatalf("unbalanced ledger entries debit=%d credit=%d, want total paid 51000", debit, credit)
	}

	// Same event id replay and a second event id for the same top-up must not
	// credit again.
	if err := svc.HandleTopUpWebhook(context.Background(), dokuSuccessEvent(tx.ReferenceID)); err != nil {
		t.Fatalf("duplicate event replay must be acknowledged: %v", err)
	}
	second := dokuSuccessEvent(tx.ReferenceID)
	second.EventID = "evt-2"
	if err := svc.HandleTopUpWebhook(context.Background(), second); err != nil {
		t.Fatalf("second success event must be acknowledged as terminal: %v", err)
	}
	if wallet.Balance != 50_000 || repo.credits != 1 || len(ledger.journals) != 1 {
		t.Fatalf("duplicate webhook credited again: balance=%d credits=%d journals=%d", wallet.Balance, repo.credits, len(ledger.journals))
	}
}

func TestTopUpWebhookFailedAndExpiredNeverCreditOrResurrect(t *testing.T) {
	for _, status := range []string{"FAILED", "EXPIRED"} {
		t.Run(status, func(t *testing.T) {
			repo, tx := newWebhookTestRepo(50_000, 0)
			ledger := &webhookTestLedger{}
			svc := NewWalletService(repo, ledger, nil, nil, nil)

			event := dokuSuccessEvent(tx.ReferenceID)
			event.EventID = "evt-terminal"
			event.RawStatus = status
			event.Amount = 50_000
			if err := svc.HandleTopUpWebhook(context.Background(), event); err != nil {
				t.Fatalf("%s webhook rejected: %v", status, err)
			}
			if tx.Status != domain.TransactionStatus(status) {
				t.Fatalf("status=%s, want %s", tx.Status, status)
			}
			if repo.credits != 0 || len(ledger.journals) != 0 {
				t.Fatalf("%s must not credit: credits=%d journals=%d", status, repo.credits, len(ledger.journals))
			}

			late := dokuSuccessEvent(tx.ReferenceID)
			late.EventID = "evt-late-success"
			late.Amount = 50_000
			if err := svc.HandleTopUpWebhook(context.Background(), late); err != nil {
				t.Fatalf("late success must be acknowledged, not errored: %v", err)
			}
			if tx.Status != domain.TransactionStatus(status) || repo.credits != 0 || len(ledger.journals) != 0 {
				t.Fatalf("late success resurrected or credited terminal transaction: status=%s credits=%d journals=%d", tx.Status, repo.credits, len(ledger.journals))
			}
		})
	}
}

func TestTopUpWebhookRejectsProviderAmountAndCurrencyMismatch(t *testing.T) {
	repo, tx := newWebhookTestRepo(50_000, 1_000)
	ledger := &webhookTestLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil)

	badAmount := dokuSuccessEvent(tx.ReferenceID)
	badAmount.Amount = 50_000 // excludes fee; DB total is 51_000
	badCurrency := dokuSuccessEvent(tx.ReferenceID)
	badCurrency.Currency = "USD"
	missingAmount := dokuSuccessEvent(tx.ReferenceID)
	missingAmount.Amount = 0
	cases := []struct {
		event domain.WalletWebhookEvent
		want  string
	}{
		{badAmount, "WALLET_TOPUP_AMOUNT_MISMATCH"},
		{badCurrency, "WALLET_TOPUP_CURRENCY_MISMATCH"},
		{missingAmount, "WALLET_TOPUP_MISSING_AMOUNT"},
	}
	for _, tc := range cases {
		if err := svc.HandleTopUpWebhook(context.Background(), tc.event); err != nil {
			t.Fatalf("%s must be acknowledged after durable exception: %v", tc.want, err)
		}
	}
	if len(repo.exceptions) != len(cases) {
		t.Fatalf("exceptions=%+v, want %d recorded rejections", repo.exceptions, len(cases))
	}
	for i, tc := range cases {
		if repo.exceptions[i].ExceptionType != tc.want {
			t.Fatalf("exception[%d]=%s, want %s", i, repo.exceptions[i].ExceptionType, tc.want)
		}
	}
	if repo.exceptions[0].ExpectedAmount == nil || *repo.exceptions[0].ExpectedAmount != 51_000 ||
		repo.exceptions[0].ActualAmount == nil || *repo.exceptions[0].ActualAmount != 50_000 {
		t.Fatalf("amount mismatch exception must carry expected 51000/actual 50000: %+v", repo.exceptions[0])
	}
	if tx.Status != domain.StatusPending || repo.credits != 0 || len(repo.events) != 0 || len(ledger.journals) != 0 {
		t.Fatalf("rejected webhook mutated state: status=%s credits=%d events=%d journals=%d", tx.Status, repo.credits, len(repo.events), len(ledger.journals))
	}
}

func TestTopUpWebhookRefusesAmbiguousReferenceAndDisabledFlag(t *testing.T) {
	repo, tx := newWebhookTestRepo(50_000, 0)
	other := *tx
	other.ID = uuid.New()
	other.WalletID = uuid.New()
	tx.ReferenceID = "TOPUP-dup"
	other.ReferenceID = "TOPUP-dup"
	repo.txs = map[string]*domain.WalletTransaction{"a": tx, "b": &other}
	ledger := &webhookTestLedger{}
	svc := NewWalletService(repo, ledger, nil, nil, nil)
	event := dokuSuccessEvent("TOPUP-dup")
	event.Amount = 50_000
	if err := svc.HandleTopUpWebhook(context.Background(), event); err != nil {
		t.Fatalf("ambiguous reference must be acknowledged after durable exception: %v", err)
	}
	if len(repo.exceptions) != 1 || repo.exceptions[0].ExceptionType != "WALLET_TOPUP_AMBIGUOUS_REFERENCE" {
		t.Fatalf("ambiguous reference exception=%+v", repo.exceptions)
	}
	if repo.credits != 0 || len(ledger.journals) != 0 {
		t.Fatalf("ambiguous reference credited wallet: credits=%d journals=%d", repo.credits, len(ledger.journals))
	}

	disabledRepo, disabledTx := newWebhookTestRepo(10_000, 0)
	flagSvc := NewWalletService(disabledRepo, ledger, nil, nil, &stubFlagReader{flag: &featureflags.FeatureFlag{IsEnabled: false}})
	disabledEvent := dokuSuccessEvent(disabledTx.ReferenceID)
	disabledEvent.Amount = 10_000
	if err := flagSvc.HandleTopUpWebhook(context.Background(), disabledEvent); err == nil {
		t.Fatal("disabled payment provider flag must reject webhook")
	}
	if disabledRepo.credits != 0 || disabledTx.Status != domain.StatusPending {
		t.Fatal("disabled provider flag must not move money")
	}
}
