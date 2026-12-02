package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// BnplLoanStatus is the loan lifecycle. A loan is never deleted: cancelling
// keeps the paid installments and reverses only the unpaid remainder.
type BnplLoanStatus string

const (
	BnplLoanPending   BnplLoanStatus = "PENDING"
	BnplLoanActive    BnplLoanStatus = "ACTIVE"
	BnplLoanSettled   BnplLoanStatus = "SETTLED"
	BnplLoanCancelled BnplLoanStatus = "CANCELLED"
	BnplLoanDefaulted BnplLoanStatus = "DEFAULTED"
)

type BnplInstallmentStatus string

const (
	BnplInstallmentPending   BnplInstallmentStatus = "PENDING"
	BnplInstallmentPaid      BnplInstallmentStatus = "PAID"
	BnplInstallmentOverdue   BnplInstallmentStatus = "OVERDUE"
	BnplInstallmentCancelled BnplInstallmentStatus = "CANCELLED"
)

type BnplDisbursementStatus string

const (
	BnplDisbursementPending BnplDisbursementStatus = "PENDING"
	BnplDisbursementPaid    BnplDisbursementStatus = "PAID"
	BnplDisbursementFailed  BnplDisbursementStatus = "FAILED"
)

var (
	ErrBnplNotEligible       = errors.New("customer is not eligible for bnpl")
	ErrBnplInvalidTransition = errors.New("invalid bnpl state transition")
	ErrBnplScheduleMismatch  = errors.New("bnpl schedule does not equal principal plus fee")
	ErrBnplLedgerUnbalanced  = errors.New("bnpl ledger entries are not balanced")
)

// BnplEligibilityRule is server-side configuration. A client can never send
// its own limit, tenor set or fee, it can only ask whether it qualifies.
type BnplEligibilityRule struct {
	ID                 uuid.UUID `json:"id"`
	MarketCode         string    `json:"market_code"`
	Currency           string    `json:"currency"`
	Enabled            bool      `json:"enabled"`
	MinAmountMinor     int64     `json:"min_amount_minor"`
	MaxAmountMinor     int64     `json:"max_amount_minor"`
	MaxLimitMinor      int64     `json:"max_limit_minor"`
	AllowedTenors      []int     `json:"allowed_tenors"`
	MonthlyInterestBps int       `json:"monthly_interest_bps"`
	MinAccountAgeDays  int       `json:"min_account_age_days"`
	MaxUtilizationBps  int       `json:"max_utilization_bps"`
	Version            int64     `json:"version"`
}

type BnplCreditProfile struct {
	ID               uuid.UUID `json:"id"`
	CustomerID       uuid.UUID `json:"customer_id"`
	MarketCode       string    `json:"market_code"`
	Currency         string    `json:"currency"`
	CreditLimitMinor int64     `json:"credit_limit_minor"`
	UsedLimitMinor   int64     `json:"used_limit_minor"`
	AccountAgeDays   int       `json:"account_age_days"`
	Status           string    `json:"status"`
	RiskTier         string    `json:"risk_tier"`
	Version          int64     `json:"version"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// AvailableLimitMinor is what is left after outstanding BNPL debt.
func (p *BnplCreditProfile) AvailableLimitMinor() int64 {
	if p == nil || p.CreditLimitMinor <= p.UsedLimitMinor {
		return 0
	}
	return p.CreditLimitMinor - p.UsedLimitMinor
}

type BnplEligibilityRequest struct {
	CustomerID  uuid.UUID `json:"customer_id"`
	MarketCode  string    `json:"market_code"`
	Currency    string    `json:"currency"`
	AmountMinor int64     `json:"amount_minor"`
	TenorMonths int       `json:"tenor_months"`
}

// BnplEligibilityDecision always carries a machine-readable reason so a
// rejection is auditable instead of a bare false.
type BnplEligibilityDecision struct {
	Eligible           bool   `json:"eligible"`
	Reason             string `json:"reason"`
	MonthlyInterestBps int    `json:"monthly_interest_bps"`
	FeeMinor           int64  `json:"fee_minor"`
	TotalMinor         int64  `json:"total_minor"`
	CreditLimitMinor   int64  `json:"credit_limit_minor"`
	AvailableLimitMinor int64 `json:"available_limit_minor"`
}

// BnplMonthlyFeeMinor is simple monthly interest, rounded half up, so the
// schedule can be split into integers that sum exactly to this value.
func BnplMonthlyFeeMinor(principalMinor int64, monthlyInterestBps int, tenorMonths int) int64 {
	if principalMinor <= 0 || monthlyInterestBps <= 0 || tenorMonths <= 0 {
		return 0
	}
	return (principalMinor*int64(monthlyInterestBps)*int64(tenorMonths) + 5000) / 10000
}

func containsInt(values []int, wanted int) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

// Evaluate answers eligibility purely from the rule and the persisted profile.
func (rule BnplEligibilityRule) Evaluate(req BnplEligibilityRequest, profile *BnplCreditProfile) BnplEligibilityDecision {
	decision := BnplEligibilityDecision{Reason: "ELIGIBLE"}
	fail := func(reason string) BnplEligibilityDecision {
		decision.Eligible = false
		decision.Reason = reason
		return decision
	}

	if !rule.Enabled {
		return fail("RULE_DISABLED")
	}
	if strings.ToLower(strings.TrimSpace(req.MarketCode)) != strings.ToLower(strings.TrimSpace(rule.MarketCode)) {
		return fail("MARKET_NOT_SUPPORTED")
	}
	if strings.ToUpper(strings.TrimSpace(req.Currency)) != strings.ToUpper(strings.TrimSpace(rule.Currency)) {
		return fail("CURRENCY_NOT_SUPPORTED")
	}
	if req.AmountMinor <= 0 {
		return fail("INVALID_AMOUNT")
	}
	if req.AmountMinor < rule.MinAmountMinor {
		return fail("BELOW_MIN_AMOUNT")
	}
	if req.AmountMinor > rule.MaxAmountMinor {
		return fail("ABOVE_MAX_AMOUNT")
	}
	if !containsInt(rule.AllowedTenors, req.TenorMonths) {
		return fail("TENOR_NOT_ALLOWED")
	}
	if profile == nil {
		return fail("NO_CREDIT_PROFILE")
	}
	if profile.Status != "ACTIVE" {
		return fail("PROFILE_SUSPENDED")
	}
	if profile.AccountAgeDays < rule.MinAccountAgeDays {
		return fail("ACCOUNT_TOO_NEW")
	}

	effectiveLimit := profile.CreditLimitMinor
	if rule.MaxLimitMinor > 0 && rule.MaxLimitMinor < effectiveLimit {
		effectiveLimit = rule.MaxLimitMinor
	}
	fee := BnplMonthlyFeeMinor(req.AmountMinor, rule.MonthlyInterestBps, req.TenorMonths)
	total := req.AmountMinor + fee

	decision.MonthlyInterestBps = rule.MonthlyInterestBps
	decision.FeeMinor = fee
	decision.TotalMinor = total
	decision.CreditLimitMinor = effectiveLimit
	if effectiveLimit <= profile.UsedLimitMinor {
		decision.AvailableLimitMinor = 0
	} else {
		decision.AvailableLimitMinor = effectiveLimit - profile.UsedLimitMinor
	}

	if total > decision.AvailableLimitMinor {
		return fail("LIMIT_EXCEEDED")
	}
	if effectiveLimit > 0 && profile.UsedLimitMinor*10000/effectiveLimit > int64(rule.MaxUtilizationBps) {
		return fail("UTILIZATION_EXCEEDED")
	}

	decision.Eligible = true
	return decision
}

type BnplLoan struct {
	ID                 uuid.UUID      `json:"id"`
	IdempotencyKey     string         `json:"idempotency_key"`
	OrderID            *uuid.UUID     `json:"order_id,omitempty"`
	CustomerID         uuid.UUID      `json:"customer_id"`
	MerchantID         *uuid.UUID     `json:"merchant_id,omitempty"`
	MarketCode         string         `json:"market_code"`
	Currency           string         `json:"currency"`
	PrincipalMinor     int64          `json:"principal_minor"`
	FeeMinor           int64          `json:"fee_minor"`
	TotalMinor         int64          `json:"total_minor"`
	TenorMonths        int            `json:"tenor_months"`
	MonthlyInterestBps int            `json:"monthly_interest_bps"`
	Status             BnplLoanStatus `json:"status"`
	Partner            string         `json:"partner"`
	PartnerLoanRef     string         `json:"partner_loan_ref,omitempty"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
	SettledAt          *time.Time     `json:"settled_at,omitempty"`
	CancelledAt        *time.Time     `json:"cancelled_at,omitempty"`
	Metadata           map[string]any `json:"metadata,omitempty"`
}

type BnplInstallment struct {
	ID                    uuid.UUID             `json:"id"`
	LoanID                uuid.UUID             `json:"loan_id"`
	Sequence              int                   `json:"sequence"`
	DueDate               time.Time             `json:"due_date"`
	PrincipalMinor        int64                 `json:"principal_minor"`
	FeeMinor              int64                 `json:"fee_minor"`
	TotalMinor            int64                 `json:"total_minor"`
	PaidMinor             int64                 `json:"paid_minor"`
	Status                BnplInstallmentStatus `json:"status"`
	PartnerInstallmentRef string                `json:"partner_installment_ref,omitempty"`
	PaidAt                *time.Time            `json:"paid_at,omitempty"`
	CreatedAt             time.Time             `json:"created_at"`
	UpdatedAt             time.Time             `json:"updated_at"`
}

type BnplMerchantDisbursement struct {
	ID             uuid.UUID              `json:"id"`
	LoanID         uuid.UUID              `json:"loan_id"`
	MerchantID     uuid.UUID              `json:"merchant_id"`
	Currency       string                 `json:"currency"`
	AmountMinor    int64                  `json:"amount_minor"`
	Status         BnplDisbursementStatus `json:"status"`
	IdempotencyKey string                 `json:"idempotency_key"`
	ProviderRef    string                 `json:"provider_ref,omitempty"`
	FailureReason  string                 `json:"failure_reason,omitempty"`
	CreatedAt      time.Time              `json:"created_at"`
	PaidAt         *time.Time             `json:"paid_at,omitempty"`
	UpdatedAt      time.Time              `json:"updated_at"`
}

type BnplDunningEvent struct {
	ID            uuid.UUID  `json:"id"`
	LoanID        uuid.UUID  `json:"loan_id"`
	InstallmentID *uuid.UUID `json:"installment_id,omitempty"`
	Stage         int        `json:"stage"`
	Action        string     `json:"action"`
	Status        string     `json:"status"`
	Reason        string     `json:"reason,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// BuildBnplSchedule splits principal and fee into tenor integer installments.
// The remainders go to the earliest installments so the sum is exact.
func BuildBnplSchedule(loan BnplLoan, start time.Time) ([]BnplInstallment, error) {
	if loan.TenorMonths <= 0 {
		return nil, fmt.Errorf("%w: tenor must be positive", ErrBnplInvalidTransition)
	}
	if loan.PrincipalMinor <= 0 || loan.FeeMinor < 0 || loan.TotalMinor != loan.PrincipalMinor+loan.FeeMinor {
		return nil, fmt.Errorf("%w: principal %d fee %d total %d", ErrBnplScheduleMismatch, loan.PrincipalMinor, loan.FeeMinor, loan.TotalMinor)
	}

	principalBase := loan.PrincipalMinor / int64(loan.TenorMonths)
	principalRemainder := loan.PrincipalMinor % int64(loan.TenorMonths)
	feeBase := loan.FeeMinor / int64(loan.TenorMonths)
	feeRemainder := loan.FeeMinor % int64(loan.TenorMonths)

	installments := make([]BnplInstallment, 0, loan.TenorMonths)
	var principalSum, feeSum int64
	for index := 0; index < loan.TenorMonths; index++ {
		principal := principalBase
		if int64(index) < principalRemainder {
			principal++
		}
		fee := feeBase
		if int64(index) < feeRemainder {
			fee++
		}
		principalSum += principal
		feeSum += fee
		installments = append(installments, BnplInstallment{
			ID:             uuid.New(),
			LoanID:         loan.ID,
			Sequence:       index + 1,
			DueDate:        start.AddDate(0, index+1, 0),
			PrincipalMinor: principal,
			FeeMinor:       fee,
			TotalMinor:     principal + fee,
			Status:         BnplInstallmentPending,
			CreatedAt:      start,
			UpdatedAt:      start,
		})
	}

	if principalSum != loan.PrincipalMinor || feeSum != loan.FeeMinor {
		return nil, fmt.Errorf("%w: split principal %d/%d fee %d/%d", ErrBnplScheduleMismatch, principalSum, loan.PrincipalMinor, feeSum, loan.FeeMinor)
	}
	return installments, nil
}

// BnplUnpaidRemainder sums what is still owed on unpaid installments.
func BnplUnpaidRemainder(installments []BnplInstallment) (principalMinor, feeMinor int64) {
	for _, installment := range installments {
		if installment.Status == BnplInstallmentPaid || installment.Status == BnplInstallmentCancelled {
			continue
		}
		principalMinor += installment.PrincipalMinor - installment.PaidMinor
		feeMinor += installment.FeeMinor
	}
	return principalMinor, feeMinor
}

// ValidateBalancedLedger rejects a journal whose debits do not equal credits.
func ValidateBalancedLedger(entries []LedgerEntry) error {
	var debit, credit int64
	for _, entry := range entries {
		if entry.DebitIDR < 0 || entry.CreditIDR < 0 {
			return fmt.Errorf("%w: negative amount on %s", ErrBnplLedgerUnbalanced, entry.AccountName)
		}
		debit += entry.DebitIDR
		credit += entry.CreditIDR
	}
	if debit != credit || debit == 0 {
		return fmt.Errorf("%w: debit %d credit %d", ErrBnplLedgerUnbalanced, debit, credit)
	}
	return nil
}

// BnplPartnerLoanRequest is the partner-neutral loan request. Changing
// partner never changes the domain: only the adapter implementation does.
type BnplPartnerLoanRequest struct {
	LoanID      uuid.UUID `json:"loan_id"`
	CustomerID  uuid.UUID `json:"customer_id"`
	MerchantID  uuid.UUID `json:"merchant_id"`
	Currency    string    `json:"currency"`
	AmountMinor int64     `json:"amount_minor"`
	FeeMinor    int64     `json:"fee_minor"`
	TenorMonths int       `json:"tenor_months"`
}

type BnplPartnerLoanResult struct {
	Approved       bool   `json:"approved"`
	PartnerLoanRef string `json:"partner_loan_ref"`
	Reason         string `json:"reason"`
}

// BnplPartner is the financing adapter contract.
type BnplPartner interface {
	Name() string
	CreateLoan(ctx context.Context, req BnplPartnerLoanRequest) (BnplPartnerLoanResult, error)
	CancelLoan(ctx context.Context, partnerLoanRef string, reason string) error
	CaptureInstallment(ctx context.Context, partnerLoanRef string, installmentRef string, amountMinor int64) error
	HealthCheck(ctx context.Context) error
}

// BnplRepository persists BNPL state. WithTx must publish the same
// transaction key the finance ledger repository reads, so a loan and its
// journal commit or roll back together.
type BnplRepository interface {
	WithTx(ctx context.Context, fn func(txCtx context.Context) error) error

	GetEligibilityRule(ctx context.Context, marketCode, currency string) (*BnplEligibilityRule, error)
	GetCreditProfile(ctx context.Context, customerID uuid.UUID, marketCode, currency string) (*BnplCreditProfile, error)
	UpsertCreditProfile(ctx context.Context, profile *BnplCreditProfile) error

	CreateLoan(ctx context.Context, loan *BnplLoan, installments []BnplInstallment, disbursement *BnplMerchantDisbursement) error
	GetLoan(ctx context.Context, loanID uuid.UUID) (*BnplLoan, error)
	GetLoanByIdempotencyKey(ctx context.Context, key string) (*BnplLoan, error)
	UpdateLoan(ctx context.Context, loan *BnplLoan) error

	ListInstallments(ctx context.Context, loanID uuid.UUID) ([]BnplInstallment, error)
	GetInstallment(ctx context.Context, loanID, installmentID uuid.UUID) (*BnplInstallment, error)
	UpdateInstallment(ctx context.Context, installment *BnplInstallment) error

	GetDisbursementByLoan(ctx context.Context, loanID uuid.UUID) (*BnplMerchantDisbursement, error)
	UpdateDisbursement(ctx context.Context, disbursement *BnplMerchantDisbursement) error

	CreateDunningEvent(ctx context.Context, event *BnplDunningEvent) error
	ListDunningEvents(ctx context.Context, loanID uuid.UUID) ([]BnplDunningEvent, error)
}
