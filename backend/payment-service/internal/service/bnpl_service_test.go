package service

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
)

// The fakes below model a real transaction: WithTx runs the callback and every
// read/write sees the same in-memory state, so a partial commit is visible the
// same way a rolled-back Postgres transaction would hide it.

type fakeBnplRepo struct {
	rule          domain.BnplEligibilityRule
	profile       *domain.BnplCreditProfile
	loans         map[uuid.UUID]*domain.BnplLoan
	loanByKey     map[string]uuid.UUID
	installments  map[uuid.UUID][]domain.BnplInstallment
	disbursements map[uuid.UUID]*domain.BnplMerchantDisbursement
	dunning       map[uuid.UUID][]domain.BnplDunningEvent
}

func newFakeBnplRepo() *fakeBnplRepo {
	return &fakeBnplRepo{
		loans:         map[uuid.UUID]*domain.BnplLoan{},
		loanByKey:     map[string]uuid.UUID{},
		installments:  map[uuid.UUID][]domain.BnplInstallment{},
		disbursements: map[uuid.UUID]*domain.BnplMerchantDisbursement{},
		dunning:       map[uuid.UUID][]domain.BnplDunningEvent{},
	}
}

func (r *fakeBnplRepo) WithTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *fakeBnplRepo) GetEligibilityRule(_ context.Context, marketCode, currency string) (*domain.BnplEligibilityRule, error) {
	if r.rule.MarketCode == "" {
		return nil, sql.ErrNoRows
	}
	rule := r.rule
	return &rule, nil
}

func (r *fakeBnplRepo) GetCreditProfile(_ context.Context, customerID uuid.UUID, marketCode, currency string) (*domain.BnplCreditProfile, error) {
	if r.profile == nil || r.profile.CustomerID != customerID {
		return nil, sql.ErrNoRows
	}
	profile := *r.profile
	return &profile, nil
}

func (r *fakeBnplRepo) UpsertCreditProfile(_ context.Context, profile *domain.BnplCreditProfile) error {
	copied := *profile
	r.profile = &copied
	return nil
}

func (r *fakeBnplRepo) CreateLoan(_ context.Context, loan *domain.BnplLoan, installments []domain.BnplInstallment, disbursement *domain.BnplMerchantDisbursement) error {
	if _, exists := r.loans[loan.ID]; exists {
		return errors.New("duplicate loan")
	}
	if _, exists := r.loanByKey[loan.IdempotencyKey]; exists {
		return errors.New("duplicate idempotency key")
	}
	copiedLoan := *loan
	r.loans[loan.ID] = &copiedLoan
	r.loanByKey[loan.IdempotencyKey] = loan.ID
	r.installments[loan.ID] = append([]domain.BnplInstallment(nil), installments...)
	if disbursement != nil {
		copiedDisbursement := *disbursement
		r.disbursements[loan.ID] = &copiedDisbursement
	}
	return nil
}

func (r *fakeBnplRepo) GetLoan(_ context.Context, loanID uuid.UUID) (*domain.BnplLoan, error) {
	loan, ok := r.loans[loanID]
	if !ok {
		return nil, sql.ErrNoRows
	}
	copied := *loan
	return &copied, nil
}

func (r *fakeBnplRepo) GetLoanByIdempotencyKey(_ context.Context, key string) (*domain.BnplLoan, error) {
	loanID, ok := r.loanByKey[key]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return r.GetLoan(context.Background(), loanID)
}

func (r *fakeBnplRepo) UpdateLoan(_ context.Context, loan *domain.BnplLoan) error {
	if _, ok := r.loans[loan.ID]; !ok {
		return sql.ErrNoRows
	}
	copied := *loan
	r.loans[loan.ID] = &copied
	return nil
}

func (r *fakeBnplRepo) ListInstallments(_ context.Context, loanID uuid.UUID) ([]domain.BnplInstallment, error) {
	return append([]domain.BnplInstallment(nil), r.installments[loanID]...), nil
}

func (r *fakeBnplRepo) GetInstallment(_ context.Context, loanID, installmentID uuid.UUID) (*domain.BnplInstallment, error) {
	for _, installment := range r.installments[loanID] {
		if installment.ID == installmentID {
			copied := installment
			return &copied, nil
		}
	}
	return nil, sql.ErrNoRows
}

func (r *fakeBnplRepo) UpdateInstallment(_ context.Context, installment *domain.BnplInstallment) error {
	existing := r.installments[installment.LoanID]
	for index := range existing {
		if existing[index].ID == installment.ID {
			existing[index] = *installment
			r.installments[installment.LoanID] = existing
			return nil
		}
	}
	return sql.ErrNoRows
}

func (r *fakeBnplRepo) GetDisbursementByLoan(_ context.Context, loanID uuid.UUID) (*domain.BnplMerchantDisbursement, error) {
	disbursement, ok := r.disbursements[loanID]
	if !ok {
		return nil, sql.ErrNoRows
	}
	copied := *disbursement
	return &copied, nil
}

func (r *fakeBnplRepo) UpdateDisbursement(_ context.Context, disbursement *domain.BnplMerchantDisbursement) error {
	copied := *disbursement
	r.disbursements[disbursement.LoanID] = &copied
	return nil
}

func (r *fakeBnplRepo) CreateDunningEvent(_ context.Context, event *domain.BnplDunningEvent) error {
	r.dunning[event.LoanID] = append(r.dunning[event.LoanID], *event)
	return nil
}

func (r *fakeBnplRepo) ListDunningEvents(_ context.Context, loanID uuid.UUID) ([]domain.BnplDunningEvent, error) {
	return append([]domain.BnplDunningEvent(nil), r.dunning[loanID]...), nil
}

type postedJournal struct {
	journal domain.LedgerJournal
	entries []domain.LedgerEntry
}

type fakeBnplLedger struct {
	posted []postedJournal
}

func (l *fakeBnplLedger) CreateJournalWithEntries(_ context.Context, journal *domain.LedgerJournal, entries []domain.LedgerEntry) error {
	for _, existing := range l.posted {
		if existing.journal.IdempotencyKey == journal.IdempotencyKey {
			return errors.New("duplicate journal")
		}
	}
	l.posted = append(l.posted, postedJournal{
		journal: *journal,
		entries: append([]domain.LedgerEntry(nil), entries...),
	})
	return nil
}

func (l *fakeBnplLedger) journalTypes() []string {
	types := make([]string, 0, len(l.posted))
	for _, posted := range l.posted {
		types = append(types, posted.journal.JournalType)
	}
	return types
}

type fakeBnplPartner struct {
	name         string
	approved     bool
	rejectReason string
	createErr    error
	captureErr   error
	cancelled    []string
}

func (p *fakeBnplPartner) Name() string { return p.name }

func (p *fakeBnplPartner) CreateLoan(_ context.Context, req domain.BnplPartnerLoanRequest) (domain.BnplPartnerLoanResult, error) {
	if p.createErr != nil {
		return domain.BnplPartnerLoanResult{}, p.createErr
	}
	if !p.approved {
		return domain.BnplPartnerLoanResult{Approved: false, Reason: p.rejectReason}, nil
	}
	return domain.BnplPartnerLoanResult{Approved: true, PartnerLoanRef: "FAKE-" + req.LoanID.String()}, nil
}

func (p *fakeBnplPartner) CancelLoan(_ context.Context, partnerLoanRef string, _ string) error {
	p.cancelled = append(p.cancelled, partnerLoanRef)
	return nil
}

func (p *fakeBnplPartner) CaptureInstallment(_ context.Context, _ string, _ string, _ int64) error {
	return p.captureErr
}

func (p *fakeBnplPartner) HealthCheck(_ context.Context) error { return nil }

type bnplFixture struct {
	repo       *fakeBnplRepo
	ledger     *fakeBnplLedger
	partner    *fakeBnplPartner
	service    *bnplService
	customerID uuid.UUID
	merchantID uuid.UUID
}

var testBnplNow = time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)

func newBnplFixture(t *testing.T) *bnplFixture {
	t.Helper()
	customerID := uuid.New()
	repo := newFakeBnplRepo()
	repo.rule = domain.BnplEligibilityRule{
		ID:                 uuid.New(),
		MarketCode:         "id-jk",
		Currency:           "IDR",
		Enabled:            true,
		MinAmountMinor:     50_000,
		MaxAmountMinor:     10_000_000,
		MaxLimitMinor:      15_000_000,
		AllowedTenors:      []int{1, 3, 6, 12},
		MonthlyInterestBps: 250,
		MinAccountAgeDays:  30,
		MaxUtilizationBps:  8000,
	}
	repo.profile = &domain.BnplCreditProfile{
		ID:               uuid.New(),
		CustomerID:       customerID,
		MarketCode:       "id-jk",
		Currency:         "IDR",
		CreditLimitMinor: 5_000_000,
		AccountAgeDays:   120,
		Status:           "ACTIVE",
	}
	ledger := &fakeBnplLedger{}
	partner := &fakeBnplPartner{name: "fake-partner", approved: true}
	service := NewBnplService(repo, ledger, partner).(*bnplService)
	service.now = func() time.Time { return testBnplNow }
	return &bnplFixture{
		repo:       repo,
		ledger:     ledger,
		partner:    partner,
		service:    service,
		customerID: customerID,
		merchantID: uuid.New(),
	}
}

func (f *bnplFixture) createLoanRequest(key string, amountMinor int64, tenorMonths int) BnplCreateLoanRequest {
	merchantID := f.merchantID
	return BnplCreateLoanRequest{
		IdempotencyKey: key,
		CustomerID:     f.customerID,
		MerchantID:     &merchantID,
		MarketCode:     "id-jk",
		Currency:       "IDR",
		AmountMinor:    amountMinor,
		TenorMonths:    tenorMonths,
	}
}

func assertJournalBalanced(t *testing.T, entries []domain.LedgerEntry) {
	t.Helper()
	var debit, credit int64
	for _, entry := range entries {
		debit += entry.DebitIDR
		credit += entry.CreditIDR
	}
	if debit != credit {
		t.Fatalf("journal unbalanced: debit %d credit %d", debit, credit)
	}
	if debit == 0 {
		t.Fatal("journal has no value")
	}
	if err := domain.ValidateBalancedLedger(entries); err != nil {
		t.Fatalf("domain balance check rejected journal: %v", err)
	}
}

func TestBnplCreateLoanIsBalancedAndScheduled(t *testing.T) {
	fixture := newBnplFixture(t)
	ctx := context.Background()

	view, err := fixture.service.CreateLoan(ctx, fixture.createLoanRequest("bnpl-create-1", 1_200_000, 3))
	if err != nil {
		t.Fatalf("CreateLoan: %v", err)
	}

	expectedFee := domain.BnplMonthlyFeeMinor(1_200_000, 250, 3)
	if view.Loan.FeeMinor != expectedFee {
		t.Fatalf("fee = %d, want %d", view.Loan.FeeMinor, expectedFee)
	}
	if view.Loan.TotalMinor != 1_200_000+expectedFee {
		t.Fatalf("total = %d, want %d", view.Loan.TotalMinor, 1_200_000+expectedFee)
	}
	if view.Loan.Status != domain.BnplLoanActive {
		t.Fatalf("status = %s, want ACTIVE", view.Loan.Status)
	}
	if view.Loan.PartnerLoanRef == "" {
		t.Fatal("partner loan reference not recorded")
	}
	if len(view.Installments) != 3 {
		t.Fatalf("installments = %d, want 3", len(view.Installments))
	}

	var principalSum, feeSum int64
	for _, installment := range view.Installments {
		principalSum += installment.PrincipalMinor
		feeSum += installment.FeeMinor
		if installment.TotalMinor != installment.PrincipalMinor+installment.FeeMinor {
			t.Fatalf("installment %d total %d != principal+fee", installment.Sequence, installment.TotalMinor)
		}
		if installment.Status != domain.BnplInstallmentPending {
			t.Fatalf("installment %d status %s, want PENDING", installment.Sequence, installment.Status)
		}
	}
	if principalSum != view.Loan.PrincipalMinor || feeSum != view.Loan.FeeMinor {
		t.Fatalf("schedule principal/fee = %d/%d, want %d/%d", principalSum, feeSum, view.Loan.PrincipalMinor, view.Loan.FeeMinor)
	}

	if len(fixture.ledger.posted) != 1 {
		t.Fatalf("journals = %d, want 1", len(fixture.ledger.posted))
	}
	creation := fixture.ledger.posted[0]
	if creation.journal.JournalType != bnplJournalCreation {
		t.Fatalf("journal type = %s, want %s", creation.journal.JournalType, bnplJournalCreation)
	}
	assertJournalBalanced(t, creation.entries)
	var debitTotal int64
	for _, entry := range creation.entries {
		debitTotal += entry.DebitIDR
	}
	if debitTotal != view.Loan.TotalMinor {
		t.Fatalf("creation journal value = %d, want %d", debitTotal, view.Loan.TotalMinor)
	}

	if view.Disbursement == nil || view.Disbursement.Status != domain.BnplDisbursementPending {
		t.Fatalf("disbursement = %+v, want PENDING", view.Disbursement)
	}
	if view.Disbursement.AmountMinor != view.Loan.PrincipalMinor {
		t.Fatalf("disbursement amount = %d, want principal %d", view.Disbursement.AmountMinor, view.Loan.PrincipalMinor)
	}
	if fixture.repo.profile.UsedLimitMinor != view.Loan.TotalMinor {
		t.Fatalf("used limit = %d, want %d", fixture.repo.profile.UsedLimitMinor, view.Loan.TotalMinor)
	}
}

func TestBnplCreateLoanIdempotentReplayReturnsSameLoan(t *testing.T) {
	fixture := newBnplFixture(t)
	ctx := context.Background()
	request := fixture.createLoanRequest("bnpl-replay", 600_000, 3)

	first, err := fixture.service.CreateLoan(ctx, request)
	if err != nil {
		t.Fatalf("first CreateLoan: %v", err)
	}
	second, err := fixture.service.CreateLoan(ctx, request)
	if err != nil {
		t.Fatalf("replay CreateLoan: %v", err)
	}

	if first.Loan.ID != second.Loan.ID {
		t.Fatalf("replay returned loan %s, want %s", second.Loan.ID, first.Loan.ID)
	}
	if len(fixture.repo.loans) != 1 {
		t.Fatalf("loans = %d, want 1", len(fixture.repo.loans))
	}
	if len(fixture.ledger.posted) != 1 {
		t.Fatalf("journals = %d, want 1 after replay", len(fixture.ledger.posted))
	}
	if fixture.repo.profile.UsedLimitMinor != first.Loan.TotalMinor {
		t.Fatalf("used limit = %d, want %d (no double charge)", fixture.repo.profile.UsedLimitMinor, first.Loan.TotalMinor)
	}
}

func TestBnplCreateLoanRejectsIneligibleRequests(t *testing.T) {
	cases := []struct {
		name        string
		amountMinor int64
		tenorMonths int
		wantReason  string
	}{
		{name: "below minimum", amountMinor: 10_000, tenorMonths: 3, wantReason: "BELOW_MIN_AMOUNT"},
		{name: "disallowed tenor", amountMinor: 600_000, tenorMonths: 9, wantReason: "TENOR_NOT_ALLOWED"},
		{name: "exceeds available limit", amountMinor: 4_900_000, tenorMonths: 6, wantReason: "LIMIT_EXCEEDED"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newBnplFixture(t)
			_, err := fixture.service.CreateLoan(context.Background(),
				fixture.createLoanRequest("bnpl-reject-"+testCase.name, testCase.amountMinor, testCase.tenorMonths))
			if !errors.Is(err, domain.ErrBnplNotEligible) {
				t.Fatalf("error = %v, want ErrBnplNotEligible", err)
			}
			var ineligible *BnplIneligibleError
			if !errors.As(err, &ineligible) {
				t.Fatalf("error = %T, want *BnplIneligibleError", err)
			}
			if ineligible.Decision.Reason != testCase.wantReason {
				t.Fatalf("reason = %s, want %s", ineligible.Decision.Reason, testCase.wantReason)
			}
			if len(fixture.repo.loans) != 0 || len(fixture.ledger.posted) != 0 {
				t.Fatalf("rejected request persisted state: loans=%d journals=%d", len(fixture.repo.loans), len(fixture.ledger.posted))
			}
			if fixture.repo.profile.UsedLimitMinor != 0 {
				t.Fatalf("used limit = %d after rejection, want 0", fixture.repo.profile.UsedLimitMinor)
			}
		})
	}
}

func TestBnplCreateLoanPartnerRejectionLeavesNoLocalState(t *testing.T) {
	fixture := newBnplFixture(t)
	fixture.partner.approved = false
	fixture.partner.rejectReason = "RISK"

	_, err := fixture.service.CreateLoan(context.Background(), fixture.createLoanRequest("bnpl-partner-reject", 600_000, 3))
	if !errors.Is(err, domain.ErrBnplNotEligible) {
		t.Fatalf("error = %v, want ErrBnplNotEligible", err)
	}
	if len(fixture.repo.loans) != 0 {
		t.Fatalf("loans = %d after partner rejection, want 0", len(fixture.repo.loans))
	}
	if len(fixture.ledger.posted) != 0 {
		t.Fatalf("journals = %d after partner rejection, want 0", len(fixture.ledger.posted))
	}
	if fixture.repo.profile.UsedLimitMinor != 0 {
		t.Fatalf("used limit = %d after partner rejection, want 0", fixture.repo.profile.UsedLimitMinor)
	}
}

func TestBnplRepayInstallmentsSettlesLoanAndReleasesLimit(t *testing.T) {
	fixture := newBnplFixture(t)
	ctx := context.Background()
	view, err := fixture.service.CreateLoan(ctx, fixture.createLoanRequest("bnpl-settle", 900_000, 3))
	if err != nil {
		t.Fatalf("CreateLoan: %v", err)
	}

	for index, installment := range view.Installments {
		paid, err := fixture.service.RepayInstallment(ctx, view.Loan.ID, installment.ID, installment.TotalMinor)
		if err != nil {
			t.Fatalf("RepayInstallment %d: %v", index+1, err)
		}
		if paid.Status != domain.BnplInstallmentPaid {
			t.Fatalf("installment %d status %s, want PAID", index+1, paid.Status)
		}
		if index < len(view.Installments)-1 {
			current, err := fixture.service.GetLoan(ctx, view.Loan.ID)
			if err != nil {
				t.Fatalf("GetLoan after repayment %d: %v", index+1, err)
			}
			if current.Loan.Status != domain.BnplLoanActive {
				t.Fatalf("loan status after repayment %d = %s, want ACTIVE", index+1, current.Loan.Status)
			}
		}
	}

	settled, err := fixture.service.GetLoan(ctx, view.Loan.ID)
	if err != nil {
		t.Fatalf("GetLoan: %v", err)
	}
	if settled.Loan.Status != domain.BnplLoanSettled {
		t.Fatalf("loan status = %s, want SETTLED", settled.Loan.Status)
	}
	if settled.Loan.SettledAt == nil {
		t.Fatal("settled_at not set")
	}
	if fixture.repo.profile.UsedLimitMinor != 0 {
		t.Fatalf("used limit = %d after settle, want 0", fixture.repo.profile.UsedLimitMinor)
	}

	if len(fixture.ledger.posted) != 1+len(view.Installments) {
		t.Fatalf("journals = %d, want %d", len(fixture.ledger.posted), 1+len(view.Installments))
	}
	for _, posted := range fixture.ledger.posted {
		assertJournalBalanced(t, posted.entries)
	}
}

func TestBnplRepayRejectsPartialPayment(t *testing.T) {
	fixture := newBnplFixture(t)
	ctx := context.Background()
	view, err := fixture.service.CreateLoan(ctx, fixture.createLoanRequest("bnpl-partial", 600_000, 3))
	if err != nil {
		t.Fatalf("CreateLoan: %v", err)
	}
	installment := view.Installments[0]

	_, err = fixture.service.RepayInstallment(ctx, view.Loan.ID, installment.ID, installment.TotalMinor-1)
	if !errors.Is(err, domain.ErrBnplInvalidTransition) {
		t.Fatalf("error = %v, want ErrBnplInvalidTransition", err)
	}
	if len(fixture.ledger.posted) != 1 {
		t.Fatalf("journals = %d after rejected partial payment, want 1", len(fixture.ledger.posted))
	}
	stored, err := fixture.repo.GetInstallment(ctx, view.Loan.ID, installment.ID)
	if err != nil {
		t.Fatalf("GetInstallment: %v", err)
	}
	if stored.Status != domain.BnplInstallmentPending || stored.PaidMinor != 0 {
		t.Fatalf("installment = %s/paid %d after rejected payment, want PENDING/0", stored.Status, stored.PaidMinor)
	}
}

func TestBnplCancelReversesOnlyUnpaidRemainder(t *testing.T) {
	fixture := newBnplFixture(t)
	ctx := context.Background()
	view, err := fixture.service.CreateLoan(ctx, fixture.createLoanRequest("bnpl-cancel", 1_200_000, 3))
	if err != nil {
		t.Fatalf("CreateLoan: %v", err)
	}
	firstInstallment := view.Installments[0]
	if _, err := fixture.service.RepayInstallment(ctx, view.Loan.ID, firstInstallment.ID, firstInstallment.TotalMinor); err != nil {
		t.Fatalf("RepayInstallment: %v", err)
	}

	if err := fixture.service.CancelLoan(ctx, view.Loan.ID, "customer cancelled order"); err != nil {
		t.Fatalf("CancelLoan: %v", err)
	}

	afterCancel, err := fixture.service.GetLoan(ctx, view.Loan.ID)
	if err != nil {
		t.Fatalf("GetLoan: %v", err)
	}
	if afterCancel.Loan.Status != domain.BnplLoanCancelled {
		t.Fatalf("loan status = %s, want CANCELLED", afterCancel.Loan.Status)
	}
	if afterCancel.Loan.CancelledAt == nil {
		t.Fatal("cancelled_at not set")
	}

	paid := afterCancel.Installments[0]
	if paid.Status != domain.BnplInstallmentPaid || paid.TotalMinor != firstInstallment.TotalMinor {
		t.Fatalf("paid installment rewritten: status %s total %d, want PAID %d", paid.Status, paid.TotalMinor, firstInstallment.TotalMinor)
	}
	for _, installment := range afterCancel.Installments[1:] {
		if installment.Status != domain.BnplInstallmentCancelled {
			t.Fatalf("installment %d status = %s, want CANCELLED", installment.Sequence, installment.Status)
		}
		if installment.TotalMinor != 0 || installment.PrincipalMinor != 0 || installment.FeeMinor != 0 {
			t.Fatalf("installment %d not zeroed: %+v", installment.Sequence, installment)
		}
	}

	cancellation := fixture.ledger.posted[len(fixture.ledger.posted)-1]
	if cancellation.journal.JournalType != bnplJournalCancellation {
		t.Fatalf("journal type = %s, want %s", cancellation.journal.JournalType, bnplJournalCancellation)
	}
	assertJournalBalanced(t, cancellation.entries)
	var debitTotal int64
	for _, entry := range cancellation.entries {
		debitTotal += entry.DebitIDR
	}
	wantReversal := view.Loan.TotalMinor - firstInstallment.TotalMinor
	if debitTotal != wantReversal {
		t.Fatalf("reversal value = %d, want unpaid remainder %d", debitTotal, wantReversal)
	}

	if fixture.repo.profile.UsedLimitMinor != 0 {
		t.Fatalf("used limit = %d after cancel, want 0", fixture.repo.profile.UsedLimitMinor)
	}
	if len(fixture.partner.cancelled) != 1 {
		t.Fatalf("partner cancellations = %d, want 1", len(fixture.partner.cancelled))
	}
}

func TestBnplDisbursementIsIdempotent(t *testing.T) {
	fixture := newBnplFixture(t)
	ctx := context.Background()
	view, err := fixture.service.CreateLoan(ctx, fixture.createLoanRequest("bnpl-disburse", 600_000, 3))
	if err != nil {
		t.Fatalf("CreateLoan: %v", err)
	}

	first, err := fixture.service.DisburseToMerchant(ctx, view.Loan.ID)
	if err != nil {
		t.Fatalf("DisburseToMerchant: %v", err)
	}
	if first.Status != domain.BnplDisbursementPaid || first.PaidAt == nil {
		t.Fatalf("disbursement = %s/paid_at %v, want PAID with timestamp", first.Status, first.PaidAt)
	}
	second, err := fixture.service.DisburseToMerchant(ctx, view.Loan.ID)
	if err != nil {
		t.Fatalf("DisburseToMerchant replay: %v", err)
	}
	if second.Status != domain.BnplDisbursementPaid {
		t.Fatalf("replay status = %s, want PAID", second.Status)
	}
	if len(fixture.ledger.posted) != 2 {
		t.Fatalf("journals = %d, want 2 (creation + one disbursement)", len(fixture.ledger.posted))
	}
	assertJournalBalanced(t, fixture.ledger.posted[1].entries)
}

func TestBnplOverdueRaisesDunningStage(t *testing.T) {
	fixture := newBnplFixture(t)
	ctx := context.Background()
	view, err := fixture.service.CreateLoan(ctx, fixture.createLoanRequest("bnpl-dunning", 600_000, 3))
	if err != nil {
		t.Fatalf("CreateLoan: %v", err)
	}
	installmentID := view.Installments[1].ID

	first, err := fixture.service.MarkInstallmentOverdue(ctx, view.Loan.ID, installmentID)
	if err != nil {
		t.Fatalf("first MarkInstallmentOverdue: %v", err)
	}
	if first.Stage != 1 || first.Status != "OPEN" {
		t.Fatalf("event = stage %d status %s, want stage 1 OPEN", first.Stage, first.Status)
	}
	second, err := fixture.service.MarkInstallmentOverdue(ctx, view.Loan.ID, installmentID)
	if err != nil {
		t.Fatalf("second MarkInstallmentOverdue: %v", err)
	}
	if second.Stage != 2 {
		t.Fatalf("second stage = %d, want 2", second.Stage)
	}
	installment, err := fixture.repo.GetInstallment(ctx, view.Loan.ID, installmentID)
	if err != nil {
		t.Fatalf("GetInstallment: %v", err)
	}
	if installment.Status != domain.BnplInstallmentOverdue {
		t.Fatalf("installment status = %s, want OVERDUE", installment.Status)
	}
	if len(fixture.ledger.posted) != 1 {
		t.Fatalf("journals = %d, dunning must not move money yet", len(fixture.ledger.posted))
	}
}

func TestBnplCaptureFailureRecordsDunningInsteadOfLosingPayment(t *testing.T) {
	fixture := newBnplFixture(t)
	ctx := context.Background()
	view, err := fixture.service.CreateLoan(ctx, fixture.createLoanRequest("bnpl-capture-gap", 600_000, 3))
	if err != nil {
		t.Fatalf("CreateLoan: %v", err)
	}
	fixture.partner.captureErr = errors.New("partner unavailable")

	installment := view.Installments[0]
	paid, err := fixture.service.RepayInstallment(ctx, view.Loan.ID, installment.ID, installment.TotalMinor)
	if err == nil {
		t.Fatal("expected partner capture error to be reported")
	}
	if paid == nil || paid.Status != domain.BnplInstallmentPaid {
		t.Fatalf("local payment lost: %+v", paid)
	}
	dunning, err := fixture.repo.ListDunningEvents(ctx, view.Loan.ID)
	if err != nil {
		t.Fatalf("ListDunningEvents: %v", err)
	}
	if len(dunning) != 1 {
		t.Fatalf("dunning events = %d, want 1 reconciliation gap", len(dunning))
	}
	if len(fixture.ledger.posted) != 2 {
		t.Fatalf("journals = %d, want creation + installment", len(fixture.ledger.posted))
	}
}
