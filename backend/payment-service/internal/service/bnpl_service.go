package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
)

// BNPL journal types. Every BNPL money movement is one of these journals, so the
// canonical ledger stays the single source of truth for money.
const (
	bnplJournalCreation     = "bnpl_loan_creation"
	bnplJournalDisbursement = "bnpl_merchant_disbursement"
	bnplJournalInstallment  = "bnpl_installment_payment"
	bnplJournalCancellation = "bnpl_loan_cancellation"

	bnplReferenceLoan = "bnpl_loan"

	bnplAccountReceivable  = "bnpl_receivable"
	bnplAccountMerchantPay = "merchant_payable"
	bnplAccountFeeRevenue  = "bnpl_fee_revenue"
	bnplAccountCashMain    = "cash_main"
)

// BnplIneligibleError carries the machine-readable rejection reason. A handler
// can surface the reason without the client ever supplying its own limit.
type BnplIneligibleError struct {
	Decision domain.BnplEligibilityDecision
}

func (e *BnplIneligibleError) Error() string {
	return fmt.Sprintf("%s: %s", domain.ErrBnplNotEligible.Error(), e.Decision.Reason)
}

func (e *BnplIneligibleError) Unwrap() error { return domain.ErrBnplNotEligible }

type BnplCreateLoanRequest struct {
	IdempotencyKey string
	CustomerID     uuid.UUID
	OrderID        *uuid.UUID
	MerchantID     *uuid.UUID
	MarketCode     string
	Currency       string
	AmountMinor    int64
	TenorMonths    int
}

type BnplLoanView struct {
	Loan         domain.BnplLoan                  `json:"loan"`
	Installments []domain.BnplInstallment         `json:"installments"`
	Disbursement *domain.BnplMerchantDisbursement `json:"disbursement,omitempty"`
	Dunning      []domain.BnplDunningEvent        `json:"dunning_events,omitempty"`
}

type BnplService interface {
	CheckEligibility(ctx context.Context, req domain.BnplEligibilityRequest) (*domain.BnplEligibilityDecision, error)
	CreateLoan(ctx context.Context, req BnplCreateLoanRequest) (*BnplLoanView, error)
	GetLoan(ctx context.Context, loanID uuid.UUID) (*BnplLoanView, error)
	DisburseToMerchant(ctx context.Context, loanID uuid.UUID) (*domain.BnplMerchantDisbursement, error)
	RepayInstallment(ctx context.Context, loanID, installmentID uuid.UUID, amountMinor int64) (*domain.BnplInstallment, error)
	MarkInstallmentOverdue(ctx context.Context, loanID, installmentID uuid.UUID) (*domain.BnplDunningEvent, error)
	CancelLoan(ctx context.Context, loanID uuid.UUID, reason string) error
}

type bnplService struct {
	repo       domain.BnplRepository
	ledgerRepo domain.FinanceLedgerRepository
	partner    domain.BnplPartner
	now        func() time.Time
}

func NewBnplService(repo domain.BnplRepository, ledgerRepo domain.FinanceLedgerRepository, partner domain.BnplPartner) BnplService {
	return &bnplService{repo: repo, ledgerRepo: ledgerRepo, partner: partner, now: time.Now}
}

// CheckEligibility answers purely from server-side configuration and the
// persisted credit profile. No client-supplied limit or fee is trusted.
func (s *bnplService) CheckEligibility(ctx context.Context, req domain.BnplEligibilityRequest) (*domain.BnplEligibilityDecision, error) {
	rule, err := s.repo.GetEligibilityRule(ctx, req.MarketCode, req.Currency)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			decision := domain.BnplEligibilityDecision{Reason: "BNPL_NOT_CONFIGURED"}
			return &decision, nil
		}
		return nil, fmt.Errorf("bnpl: read eligibility rule: %w", err)
	}
	profile, err := s.repo.GetCreditProfile(ctx, req.CustomerID, req.MarketCode, req.Currency)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("bnpl: read credit profile: %w", err)
	}
	decision := rule.Evaluate(req, profile)
	return &decision, nil
}

// CreateLoan re-evaluates eligibility inside the write path, then persists the
// loan, its installment schedule, the creation journal and the merchant
// disbursement record in one transaction.
func (s *bnplService) CreateLoan(ctx context.Context, req BnplCreateLoanRequest) (*BnplLoanView, error) {
	if req.IdempotencyKey == "" {
		return nil, fmt.Errorf("bnpl: idempotency key is required")
	}
	if req.CustomerID == uuid.Nil {
		return nil, fmt.Errorf("bnpl: customer id is required")
	}
	if existing, err := s.repo.GetLoanByIdempotencyKey(ctx, req.IdempotencyKey); err == nil && existing != nil {
		return s.loadView(ctx, existing)
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("bnpl: read idempotent loan: %w", err)
	}

	eligibilityReq := domain.BnplEligibilityRequest{
		CustomerID:  req.CustomerID,
		MarketCode:  req.MarketCode,
		Currency:    req.Currency,
		AmountMinor: req.AmountMinor,
		TenorMonths: req.TenorMonths,
	}
	decision, err := s.CheckEligibility(ctx, eligibilityReq)
	if err != nil {
		return nil, err
	}
	if !decision.Eligible {
		return nil, &BnplIneligibleError{Decision: *decision}
	}

	loan := domain.BnplLoan{
		ID:                 uuid.New(),
		IdempotencyKey:     req.IdempotencyKey,
		OrderID:            req.OrderID,
		CustomerID:         req.CustomerID,
		MerchantID:         req.MerchantID,
		MarketCode:         strings.ToLower(strings.TrimSpace(req.MarketCode)),
		Currency:           strings.ToUpper(strings.TrimSpace(req.Currency)),
		PrincipalMinor:     req.AmountMinor,
		FeeMinor:           decision.FeeMinor,
		TotalMinor:         decision.TotalMinor,
		TenorMonths:        req.TenorMonths,
		MonthlyInterestBps: decision.MonthlyInterestBps,
		Status:             domain.BnplLoanPending,
		Partner:            s.partner.Name(),
		Metadata:           map[string]any{"eligibility_reason": decision.Reason},
	}

	// Partner approval happens before any local state is written, so a rejected
	// loan leaves no row behind.
	partnerResult, err := s.partner.CreateLoan(ctx, domain.BnplPartnerLoanRequest{
		LoanID:      loan.ID,
		CustomerID:  loan.CustomerID,
		MerchantID:  derefUUID(req.MerchantID),
		Currency:    loan.Currency,
		AmountMinor: loan.PrincipalMinor,
		FeeMinor:    loan.FeeMinor,
		TenorMonths: loan.TenorMonths,
	})
	if err != nil {
		return nil, fmt.Errorf("bnpl: partner create loan: %w", err)
	}
	if !partnerResult.Approved {
		return nil, &BnplIneligibleError{Decision: domain.BnplEligibilityDecision{Reason: "PARTNER_REJECTED:" + partnerResult.Reason}}
	}

	now := s.now()
	loan.Status = domain.BnplLoanActive
	loan.PartnerLoanRef = partnerResult.PartnerLoanRef
	loan.CreatedAt = now
	loan.UpdatedAt = now

	installments, err := domain.BuildBnplSchedule(loan, now)
	if err != nil {
		return nil, err
	}

	entries := []domain.LedgerEntry{
		{AccountName: bnplAccountReceivable, DebitIDR: loan.TotalMinor},
		{AccountName: bnplAccountMerchantPay, CreditIDR: loan.PrincipalMinor},
	}
	if loan.FeeMinor > 0 {
		entries = append(entries, domain.LedgerEntry{AccountName: bnplAccountFeeRevenue, CreditIDR: loan.FeeMinor})
	}
	if err := domain.ValidateBalancedLedger(entries); err != nil {
		return nil, err
	}

	disbursement := &domain.BnplMerchantDisbursement{
		ID:             uuid.New(),
		LoanID:         loan.ID,
		MerchantID:     derefUUID(req.MerchantID),
		Currency:       loan.Currency,
		AmountMinor:    loan.PrincipalMinor,
		Status:         domain.BnplDisbursementPending,
		IdempotencyKey: "BNPL-DISBURSE-" + loan.ID.String(),
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	journal := &domain.LedgerJournal{
		JournalType:    bnplJournalCreation,
		ReferenceType:  bnplReferenceLoan,
		ReferenceID:    loan.ID.String(),
		IdempotencyKey: "BNPL-LOAN-" + loan.ID.String(),
		Reason:         "BNPL loan created: merchant receivable financed",
		Metadata:       map[string]any{"market_code": loan.MarketCode, "tenor_months": loan.TenorMonths, "partner": loan.Partner},
		CreatedBy:      req.CustomerID.String(),
		ActorRole:      "customer",
	}

	err = s.repo.WithTx(ctx, func(txCtx context.Context) error {
		profile, err := s.repo.GetCreditProfile(txCtx, loan.CustomerID, loan.MarketCode, loan.Currency)
		if err != nil {
			return fmt.Errorf("bnpl: reload credit profile: %w", err)
		}
		rule, err := s.repo.GetEligibilityRule(txCtx, loan.MarketCode, loan.Currency)
		if err != nil {
			return fmt.Errorf("bnpl: reload eligibility rule: %w", err)
		}
		if verdict := rule.Evaluate(eligibilityReq, profile); !verdict.Eligible {
			return &BnplIneligibleError{Decision: verdict}
		}

		profile.UsedLimitMinor += loan.TotalMinor
		profile.Version++
		profile.UpdatedAt = now
		if err := s.repo.UpsertCreditProfile(txCtx, profile); err != nil {
			return fmt.Errorf("bnpl: update credit profile: %w", err)
		}
		if err := s.repo.CreateLoan(txCtx, &loan, installments, disbursement); err != nil {
			return fmt.Errorf("bnpl: create loan: %w", err)
		}
		if err := s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("bnpl: write creation journal: %w", err)
		}
		return nil
	})
	if err != nil {
		// The partner loan exists but our state did not commit; cancel it so the
		// partner does not hold a phantom loan.
		_ = s.partner.CancelLoan(context.WithoutCancel(ctx), partnerResult.PartnerLoanRef, "local transaction failed")
		return nil, err
	}

	return &BnplLoanView{Loan: loan, Installments: installments, Disbursement: disbursement}, nil
}

func (s *bnplService) GetLoan(ctx context.Context, loanID uuid.UUID) (*BnplLoanView, error) {
	loan, err := s.repo.GetLoan(ctx, loanID)
	if err != nil {
		return nil, err
	}
	return s.loadView(ctx, loan)
}

func (s *bnplService) loadView(ctx context.Context, loan *domain.BnplLoan) (*BnplLoanView, error) {
	installments, err := s.repo.ListInstallments(ctx, loan.ID)
	if err != nil {
		return nil, fmt.Errorf("bnpl: list installments: %w", err)
	}
	dunning, err := s.repo.ListDunningEvents(ctx, loan.ID)
	if err != nil {
		return nil, fmt.Errorf("bnpl: list dunning events: %w", err)
	}
	disbursement, err := s.repo.GetDisbursementByLoan(ctx, loan.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("bnpl: read disbursement: %w", err)
	}
	return &BnplLoanView{Loan: *loan, Installments: installments, Disbursement: disbursement, Dunning: dunning}, nil
}

// DisburseToMerchant pays the merchant early, tracked separately from the
// customer liability. It is idempotent: a PAID disbursement is returned as is.
func (s *bnplService) DisburseToMerchant(ctx context.Context, loanID uuid.UUID) (*domain.BnplMerchantDisbursement, error) {
	var result *domain.BnplMerchantDisbursement
	err := s.repo.WithTx(ctx, func(txCtx context.Context) error {
		loan, err := s.repo.GetLoan(txCtx, loanID)
		if err != nil {
			return err
		}
		if loan.Status != domain.BnplLoanActive {
			return fmt.Errorf("%w: cannot disburse loan in status %s", domain.ErrBnplInvalidTransition, loan.Status)
		}
		disbursement, err := s.repo.GetDisbursementByLoan(txCtx, loanID)
		if err != nil {
			return fmt.Errorf("bnpl: read disbursement: %w", err)
		}
		if disbursement.Status == domain.BnplDisbursementPaid {
			result = disbursement
			return nil
		}

		now := s.now()
		disbursement.Status = domain.BnplDisbursementPaid
		disbursement.PaidAt = &now
		disbursement.UpdatedAt = now
		if err := s.repo.UpdateDisbursement(txCtx, disbursement); err != nil {
			return fmt.Errorf("bnpl: update disbursement: %w", err)
		}

		entries := []domain.LedgerEntry{
			{AccountName: bnplAccountMerchantPay, DebitIDR: disbursement.AmountMinor},
			{AccountName: bnplAccountCashMain, CreditIDR: disbursement.AmountMinor},
		}
		if err := domain.ValidateBalancedLedger(entries); err != nil {
			return err
		}
		journal := &domain.LedgerJournal{
			JournalType:    bnplJournalDisbursement,
			ReferenceType:  bnplReferenceLoan,
			ReferenceID:    loan.ID.String(),
			IdempotencyKey: "BNPL-DISBURSE-" + loan.ID.String(),
			Reason:         "BNPL principal disbursed to merchant",
			Metadata:       map[string]any{"merchant_id": disbursement.MerchantID.String()},
			CreatedBy:      "system",
			ActorRole:      "system",
		}
		if err := s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("bnpl: write disbursement journal: %w", err)
		}
		result = disbursement
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// RepayInstallment records a full installment payment against the canonical
// ledger and releases the customer's limit. Partial payment is rejected rather
// than silently shrinking the schedule.
func (s *bnplService) RepayInstallment(ctx context.Context, loanID, installmentID uuid.UUID, amountMinor int64) (*domain.BnplInstallment, error) {
	var result *domain.BnplInstallment
	err := s.repo.WithTx(ctx, func(txCtx context.Context) error {
		loan, err := s.repo.GetLoan(txCtx, loanID)
		if err != nil {
			return err
		}
		if loan.Status != domain.BnplLoanActive {
			return fmt.Errorf("%w: cannot repay loan in status %s", domain.ErrBnplInvalidTransition, loan.Status)
		}
		installment, err := s.repo.GetInstallment(txCtx, loanID, installmentID)
		if err != nil {
			return err
		}
		if installment.Status == domain.BnplInstallmentPaid {
			result = installment
			return nil
		}
		if installment.Status == domain.BnplInstallmentCancelled {
			return fmt.Errorf("%w: installment is cancelled", domain.ErrBnplInvalidTransition)
		}
		remaining := installment.TotalMinor - installment.PaidMinor
		if remaining <= 0 {
			return fmt.Errorf("%w: nothing left to pay", domain.ErrBnplInvalidTransition)
		}
		if amountMinor != remaining {
			return fmt.Errorf("%w: amount %d does not match outstanding %d", domain.ErrBnplInvalidTransition, amountMinor, remaining)
		}

		now := s.now()
		installment.PaidMinor = installment.TotalMinor
		installment.Status = domain.BnplInstallmentPaid
		installment.PaidAt = &now
		installment.UpdatedAt = now
		if err := s.repo.UpdateInstallment(txCtx, installment); err != nil {
			return fmt.Errorf("bnpl: update installment: %w", err)
		}

		entries := []domain.LedgerEntry{
			{AccountName: bnplAccountCashMain, DebitIDR: amountMinor},
			{AccountName: bnplAccountReceivable, CreditIDR: amountMinor},
		}
		if err := domain.ValidateBalancedLedger(entries); err != nil {
			return err
		}
		journal := &domain.LedgerJournal{
			JournalType:    bnplJournalInstallment,
			ReferenceType:  bnplReferenceLoan,
			ReferenceID:    loan.ID.String(),
			IdempotencyKey: "BNPL-REPAY-" + installment.ID.String(),
			Reason:         fmt.Sprintf("BNPL installment %d paid", installment.Sequence),
			Metadata:       map[string]any{"installment_id": installment.ID.String(), "sequence": installment.Sequence},
			CreatedBy:      loan.CustomerID.String(),
			ActorRole:      "customer",
		}
		if err := s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("bnpl: write installment journal: %w", err)
		}

		profile, err := s.repo.GetCreditProfile(txCtx, loan.CustomerID, loan.MarketCode, loan.Currency)
		if err != nil {
			return fmt.Errorf("bnpl: reload credit profile: %w", err)
		}
		profile.UsedLimitMinor = maxInt64(0, profile.UsedLimitMinor-installment.TotalMinor)
		profile.Version++
		profile.UpdatedAt = now
		if err := s.repo.UpsertCreditProfile(txCtx, profile); err != nil {
			return fmt.Errorf("bnpl: release credit limit: %w", err)
		}

		installments, err := s.repo.ListInstallments(txCtx, loan.ID)
		if err != nil {
			return fmt.Errorf("bnpl: list installments: %w", err)
		}
		if allInstallmentsSettled(installments) {
			loan.Status = domain.BnplLoanSettled
			loan.SettledAt = &now
			loan.UpdatedAt = now
			if err := s.repo.UpdateLoan(txCtx, loan); err != nil {
				return fmt.Errorf("bnpl: settle loan: %w", err)
			}
		}
		result = installment
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Partner capture is external; if it fails the local payment is kept and a
	// dunning event records the reconciliation gap instead of losing the trail.
	loan, err := s.repo.GetLoan(ctx, loanID)
	if err == nil && loan.PartnerLoanRef != "" {
		if err := s.partner.CaptureInstallment(ctx, loan.PartnerLoanRef, result.ID.String(), result.TotalMinor); err != nil {
			// The installment is already PAID locally, so it cannot move to
			// OVERDUE; the gap is recorded as its own dunning action instead.
			event := &domain.BnplDunningEvent{
				ID:            uuid.New(),
				LoanID:        loanID,
				InstallmentID: &result.ID,
				Stage:         1,
				Action:        "CAPTURE_MISMATCH",
				Status:        "OPEN",
				Reason:        fmt.Sprintf("partner capture failed for installment %d: %v", result.Sequence, err),
				CreatedAt:     s.now(),
			}
			if createErr := s.repo.CreateDunningEvent(ctx, event); createErr != nil {
				return result, fmt.Errorf("bnpl: partner installment capture failed: %w (dunning record also failed: %v)", err, createErr)
			}
			return result, fmt.Errorf("bnpl: partner installment capture failed: %w", err)
		}
	}
	return result, nil
}

// MarkInstallmentOverdue moves an unpaid installment into the documented
// dunning flow: status OVERDUE plus an OPEN dunning event with the next stage.
func (s *bnplService) MarkInstallmentOverdue(ctx context.Context, loanID, installmentID uuid.UUID) (*domain.BnplDunningEvent, error) {
	var event *domain.BnplDunningEvent
	err := s.repo.WithTx(ctx, func(txCtx context.Context) error {
		loan, err := s.repo.GetLoan(txCtx, loanID)
		if err != nil {
			return err
		}
		if loan.Status != domain.BnplLoanActive {
			return fmt.Errorf("%w: cannot dun loan in status %s", domain.ErrBnplInvalidTransition, loan.Status)
		}
		installment, err := s.repo.GetInstallment(txCtx, loanID, installmentID)
		if err != nil {
			return err
		}
		if installment.Status == domain.BnplInstallmentPaid || installment.Status == domain.BnplInstallmentCancelled {
			return fmt.Errorf("%w: installment is already %s", domain.ErrBnplInvalidTransition, installment.Status)
		}

		now := s.now()
		previous, err := s.repo.ListDunningEvents(txCtx, loanID)
		if err != nil {
			return fmt.Errorf("bnpl: list dunning events: %w", err)
		}
		stage := 1
		for _, existing := range previous {
			if existing.InstallmentID != nil && *existing.InstallmentID == installmentID && existing.Stage >= stage {
				stage = existing.Stage + 1
			}
		}

		if installment.Status != domain.BnplInstallmentOverdue {
			installment.Status = domain.BnplInstallmentOverdue
			installment.UpdatedAt = now
			if err := s.repo.UpdateInstallment(txCtx, installment); err != nil {
				return fmt.Errorf("bnpl: mark installment overdue: %w", err)
			}
		}

		event = &domain.BnplDunningEvent{
			ID:            uuid.New(),
			LoanID:        loanID,
			InstallmentID: &installment.ID,
			Stage:         stage,
			Action:        "OVERDUE_NOTICE",
			Status:        "OPEN",
			Reason:        fmt.Sprintf("installment %d unpaid after due date %s", installment.Sequence, installment.DueDate.Format("2006-01-02")),
			CreatedAt:     now,
		}
		if err := s.repo.CreateDunningEvent(txCtx, event); err != nil {
			return fmt.Errorf("bnpl: create dunning event: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return event, nil
}

// CancelLoan reverses the unpaid remainder and keeps paid installments intact,
// so a refund never rewrites money the customer already paid.
func (s *bnplService) CancelLoan(ctx context.Context, loanID uuid.UUID, reason string) error {
	var partnerRef string
	err := s.repo.WithTx(ctx, func(txCtx context.Context) error {
		loan, err := s.repo.GetLoan(txCtx, loanID)
		if err != nil {
			return err
		}
		switch loan.Status {
		case domain.BnplLoanCancelled:
			return nil
		case domain.BnplLoanActive, domain.BnplLoanPending:
		default:
			return fmt.Errorf("%w: cannot cancel loan in status %s", domain.ErrBnplInvalidTransition, loan.Status)
		}
		partnerRef = loan.PartnerLoanRef

		installments, err := s.repo.ListInstallments(txCtx, loanID)
		if err != nil {
			return fmt.Errorf("bnpl: list installments: %w", err)
		}
		unpaidPrincipal, unpaidFee := domain.BnplUnpaidRemainder(installments)
		unpaidTotal := unpaidPrincipal + unpaidFee

		now := s.now()
		for index := range installments {
			installment := &installments[index]
			if installment.Status == domain.BnplInstallmentPaid || installment.Status == domain.BnplInstallmentCancelled {
				continue
			}
			installment.PrincipalMinor = 0
			installment.FeeMinor = 0
			installment.TotalMinor = 0
			installment.PaidMinor = 0
			installment.Status = domain.BnplInstallmentCancelled
			installment.UpdatedAt = now
			if err := s.repo.UpdateInstallment(txCtx, installment); err != nil {
				return fmt.Errorf("bnpl: cancel installment: %w", err)
			}
		}

		loan.Status = domain.BnplLoanCancelled
		loan.CancelledAt = &now
		loan.UpdatedAt = now
		if err := s.repo.UpdateLoan(txCtx, loan); err != nil {
			return fmt.Errorf("bnpl: cancel loan: %w", err)
		}

		if unpaidTotal > 0 {
			entries := []domain.LedgerEntry{
				{AccountName: bnplAccountMerchantPay, DebitIDR: unpaidPrincipal},
				{AccountName: bnplAccountReceivable, CreditIDR: unpaidTotal},
			}
			if unpaidFee > 0 {
				entries = append(entries, domain.LedgerEntry{AccountName: bnplAccountFeeRevenue, DebitIDR: unpaidFee})
			}
			if err := domain.ValidateBalancedLedger(entries); err != nil {
				return err
			}
			journal := &domain.LedgerJournal{
				JournalType:    bnplJournalCancellation,
				ReferenceType:  bnplReferenceLoan,
				ReferenceID:    loan.ID.String(),
				IdempotencyKey: "BNPL-CANCEL-" + loan.ID.String(),
				Reason:         "BNPL loan cancelled: unpaid remainder reversed",
				Metadata:       map[string]any{"reason": reason, "unpaid_principal_minor": unpaidPrincipal, "unpaid_fee_minor": unpaidFee},
				CreatedBy:      "system",
				ActorRole:      "system",
			}
			if err := s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
				return fmt.Errorf("bnpl: write cancellation journal: %w", err)
			}
		}

		profile, err := s.repo.GetCreditProfile(txCtx, loan.CustomerID, loan.MarketCode, loan.Currency)
		if err != nil {
			return fmt.Errorf("bnpl: reload credit profile: %w", err)
		}
		profile.UsedLimitMinor = maxInt64(0, profile.UsedLimitMinor-unpaidTotal)
		profile.Version++
		profile.UpdatedAt = now
		if err := s.repo.UpsertCreditProfile(txCtx, profile); err != nil {
			return fmt.Errorf("bnpl: release credit limit: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if partnerRef != "" {
		// Best effort: the local reversal already committed and is the record of
		// truth, so a partner failure must not roll the cancellation back.
		_ = s.partner.CancelLoan(context.WithoutCancel(ctx), partnerRef, reason)
	}
	return nil
}

func derefUUID(value *uuid.UUID) uuid.UUID {
	if value == nil {
		return uuid.Nil
	}
	return *value
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func allInstallmentsSettled(installments []domain.BnplInstallment) bool {
	if len(installments) == 0 {
		return false
	}
	for _, installment := range installments {
		if installment.Status != domain.BnplInstallmentPaid && installment.Status != domain.BnplInstallmentCancelled {
			return false
		}
	}
	return true
}
