package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"tembus/payment-service/internal/domain"
)

type postgresBnplRepository struct {
	*postgresWalletRepository
}

// NewPostgresBnplRepository reuses the wallet repository transaction plumbing so
// a BNPL loan and its ledger journal share one transaction key.
func NewPostgresBnplRepository(db, readDB *sql.DB) domain.BnplRepository {
	return &postgresBnplRepository{&postgresWalletRepository{db: db, readDB: readDB}}
}

func (r *postgresBnplRepository) GetEligibilityRule(ctx context.Context, marketCode, currency string) (*domain.BnplEligibilityRule, error) {
	query := `SELECT id, market_code, currency, enabled, min_amount_minor, max_amount_minor, max_limit_minor,
		allowed_tenors, monthly_interest_bps, min_account_age_days, max_utilization_bps, version
		FROM bnpl_eligibility_rules
		WHERE lower(market_code) = lower($1) AND upper(currency) = upper($2)`

	var rule domain.BnplEligibilityRule
	// lib/pq can only decode integer arrays into pq.Int64Array, not []int.
	var allowedTenors pq.Int64Array
	err := r.queryRowContext(ctx, false, query, marketCode, currency).Scan(
		&rule.ID, &rule.MarketCode, &rule.Currency, &rule.Enabled, &rule.MinAmountMinor, &rule.MaxAmountMinor,
		&rule.MaxLimitMinor, &allowedTenors, &rule.MonthlyInterestBps, &rule.MinAccountAgeDays,
		&rule.MaxUtilizationBps, &rule.Version,
	)
	if err != nil {
		return nil, err
	}
	rule.AllowedTenors = make([]int, len(allowedTenors))
	for i, tenor := range allowedTenors {
		rule.AllowedTenors[i] = int(tenor)
	}
	return &rule, nil
}

func (r *postgresBnplRepository) GetCreditProfile(ctx context.Context, customerID uuid.UUID, marketCode, currency string) (*domain.BnplCreditProfile, error) {
	query := `SELECT id, customer_id, market_code, currency, credit_limit_minor, used_limit_minor,
		account_age_days, status, risk_tier, version, created_at, updated_at
		FROM bnpl_credit_profiles
		WHERE customer_id = $1 AND lower(market_code) = lower($2) AND upper(currency) = upper($3)`

	var profile domain.BnplCreditProfile
	err := r.queryRowContext(ctx, false, query, customerID, marketCode, currency).Scan(
		&profile.ID, &profile.CustomerID, &profile.MarketCode, &profile.Currency, &profile.CreditLimitMinor,
		&profile.UsedLimitMinor, &profile.AccountAgeDays, &profile.Status, &profile.RiskTier, &profile.Version,
		&profile.CreatedAt, &profile.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &profile, nil
}

func (r *postgresBnplRepository) UpsertCreditProfile(ctx context.Context, profile *domain.BnplCreditProfile) error {
	if profile.ID == uuid.Nil {
		profile.ID = uuid.New()
	}
	query := `INSERT INTO bnpl_credit_profiles
		(id, customer_id, market_code, currency, credit_limit_minor, used_limit_minor, account_age_days, status, risk_tier, version, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW(), NOW())
		ON CONFLICT (customer_id, market_code, currency) DO UPDATE SET
			credit_limit_minor = EXCLUDED.credit_limit_minor,
			used_limit_minor = EXCLUDED.used_limit_minor,
			account_age_days = EXCLUDED.account_age_days,
			status = EXCLUDED.status,
			risk_tier = EXCLUDED.risk_tier,
			version = EXCLUDED.version,
			updated_at = NOW()`

	_, err := r.execContext(ctx, query,
		profile.ID, profile.CustomerID, profile.MarketCode, profile.Currency, profile.CreditLimitMinor,
		profile.UsedLimitMinor, profile.AccountAgeDays, profile.Status, profile.RiskTier, profile.Version,
	)
	if err != nil {
		return fmt.Errorf("upsert bnpl credit profile: %w", err)
	}
	return nil
}

func (r *postgresBnplRepository) CreateLoan(ctx context.Context, loan *domain.BnplLoan, installments []domain.BnplInstallment, disbursement *domain.BnplMerchantDisbursement) error {
	metadata, err := json.Marshal(loan.Metadata)
	if err != nil {
		metadata = []byte("{}")
	}
	query := `INSERT INTO bnpl_loans
		(id, idempotency_key, order_id, customer_id, merchant_id, market_code, currency, principal_minor, fee_minor,
		 total_minor, tenor_months, monthly_interest_bps, status, partner, partner_loan_ref, created_at, updated_at, metadata)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`

	_, err = r.execContext(ctx, query,
		loan.ID, loan.IdempotencyKey, loan.OrderID, loan.CustomerID, loan.MerchantID, loan.MarketCode, loan.Currency,
		loan.PrincipalMinor, loan.FeeMinor, loan.TotalMinor, loan.TenorMonths, loan.MonthlyInterestBps, loan.Status,
		loan.Partner, nullableString(loan.PartnerLoanRef), loan.CreatedAt, loan.UpdatedAt, string(metadata),
	)
	if err != nil {
		return fmt.Errorf("insert bnpl loan: %w", err)
	}

	for _, installment := range installments {
		if err := r.insertInstallment(ctx, &installment); err != nil {
			return err
		}
	}

	if disbursement != nil && disbursement.MerchantID != uuid.Nil {
		disbursementQuery := `INSERT INTO bnpl_merchant_disbursements
			(id, loan_id, merchant_id, currency, amount_minor, status, idempotency_key, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`
		_, err = r.execContext(ctx, disbursementQuery,
			disbursement.ID, disbursement.LoanID, disbursement.MerchantID, disbursement.Currency,
			disbursement.AmountMinor, disbursement.Status, disbursement.IdempotencyKey,
			disbursement.CreatedAt, disbursement.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert bnpl disbursement: %w", err)
		}
	}
	return nil
}

func (r *postgresBnplRepository) insertInstallment(ctx context.Context, installment *domain.BnplInstallment) error {
	query := `INSERT INTO bnpl_installments
		(id, loan_id, sequence, due_date, principal_minor, fee_minor, total_minor, paid_minor, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`
	_, err := r.execContext(ctx, query,
		installment.ID, installment.LoanID, installment.Sequence, installment.DueDate, installment.PrincipalMinor,
		installment.FeeMinor, installment.TotalMinor, installment.PaidMinor, installment.Status,
		installment.CreatedAt, installment.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert bnpl installment: %w", err)
	}
	return nil
}

func (r *postgresBnplRepository) GetLoan(ctx context.Context, loanID uuid.UUID) (*domain.BnplLoan, error) {
	query := `SELECT id, idempotency_key, order_id, customer_id, merchant_id, market_code, currency,
		principal_minor, fee_minor, total_minor, tenor_months, monthly_interest_bps, status, partner,
		COALESCE(partner_loan_ref, ''), created_at, updated_at, settled_at, cancelled_at, metadata
		FROM bnpl_loans WHERE id = $1`

	var loan domain.BnplLoan
	var metadata []byte
	err := r.queryRowContext(ctx, false, query, loanID).Scan(
		&loan.ID, &loan.IdempotencyKey, &loan.OrderID, &loan.CustomerID, &loan.MerchantID, &loan.MarketCode,
		&loan.Currency, &loan.PrincipalMinor, &loan.FeeMinor, &loan.TotalMinor, &loan.TenorMonths,
		&loan.MonthlyInterestBps, &loan.Status, &loan.Partner, &loan.PartnerLoanRef, &loan.CreatedAt,
		&loan.UpdatedAt, &loan.SettledAt, &loan.CancelledAt, &metadata,
	)
	if err != nil {
		return nil, err
	}
	if len(metadata) > 0 {
		_ = json.Unmarshal(metadata, &loan.Metadata)
	}
	return &loan, nil
}

func (r *postgresBnplRepository) GetLoanByIdempotencyKey(ctx context.Context, key string) (*domain.BnplLoan, error) {
	var loanID uuid.UUID
	err := r.queryRowContext(ctx, false, `SELECT id FROM bnpl_loans WHERE idempotency_key = $1`, key).Scan(&loanID)
	if err != nil {
		return nil, err
	}
	return r.GetLoan(ctx, loanID)
}

func (r *postgresBnplRepository) UpdateLoan(ctx context.Context, loan *domain.BnplLoan) error {
	query := `UPDATE bnpl_loans SET status = $2, partner_loan_ref = $3, updated_at = $4, settled_at = $5, cancelled_at = $6
		WHERE id = $1`
	result, err := r.execContext(ctx, query, loan.ID, loan.Status, nullableString(loan.PartnerLoanRef),
		loan.UpdatedAt, loan.SettledAt, loan.CancelledAt)
	if err != nil {
		return fmt.Errorf("update bnpl loan: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *postgresBnplRepository) ListInstallments(ctx context.Context, loanID uuid.UUID) ([]domain.BnplInstallment, error) {
	query := `SELECT id, loan_id, sequence, due_date, principal_minor, fee_minor, total_minor, paid_minor,
		status, COALESCE(partner_installment_ref, ''), paid_at, created_at, updated_at
		FROM bnpl_installments WHERE loan_id = $1 ORDER BY sequence ASC`

	rows, err := r.queryContext(ctx, false, query, loanID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var installments []domain.BnplInstallment
	for rows.Next() {
		var installment domain.BnplInstallment
		if err := rows.Scan(
			&installment.ID, &installment.LoanID, &installment.Sequence, &installment.DueDate,
			&installment.PrincipalMinor, &installment.FeeMinor, &installment.TotalMinor, &installment.PaidMinor,
			&installment.Status, &installment.PartnerInstallmentRef, &installment.PaidAt,
			&installment.CreatedAt, &installment.UpdatedAt,
		); err != nil {
			return nil, err
		}
		installments = append(installments, installment)
	}
	return installments, rows.Err()
}

func (r *postgresBnplRepository) GetInstallment(ctx context.Context, loanID, installmentID uuid.UUID) (*domain.BnplInstallment, error) {
	query := `SELECT id, loan_id, sequence, due_date, principal_minor, fee_minor, total_minor, paid_minor,
		status, COALESCE(partner_installment_ref, ''), paid_at, created_at, updated_at
		FROM bnpl_installments WHERE loan_id = $1 AND id = $2`

	var installment domain.BnplInstallment
	err := r.queryRowContext(ctx, false, query, loanID, installmentID).Scan(
		&installment.ID, &installment.LoanID, &installment.Sequence, &installment.DueDate,
		&installment.PrincipalMinor, &installment.FeeMinor, &installment.TotalMinor, &installment.PaidMinor,
		&installment.Status, &installment.PartnerInstallmentRef, &installment.PaidAt,
		&installment.CreatedAt, &installment.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &installment, nil
}

func (r *postgresBnplRepository) UpdateInstallment(ctx context.Context, installment *domain.BnplInstallment) error {
	query := `UPDATE bnpl_installments SET principal_minor = $3, fee_minor = $4, total_minor = $5, paid_minor = $6,
		status = $7, partner_installment_ref = $8, paid_at = $9, updated_at = $10
		WHERE loan_id = $1 AND id = $2`
	result, err := r.execContext(ctx, query, installment.LoanID, installment.ID, installment.PrincipalMinor,
		installment.FeeMinor, installment.TotalMinor, installment.PaidMinor, installment.Status,
		nullableString(installment.PartnerInstallmentRef), installment.PaidAt, installment.UpdatedAt)
	if err != nil {
		return fmt.Errorf("update bnpl installment: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *postgresBnplRepository) GetDisbursementByLoan(ctx context.Context, loanID uuid.UUID) (*domain.BnplMerchantDisbursement, error) {
	query := `SELECT id, loan_id, merchant_id, currency, amount_minor, status, idempotency_key,
		COALESCE(provider_ref, ''), COALESCE(failure_reason, ''), created_at, paid_at, updated_at
		FROM bnpl_merchant_disbursements WHERE loan_id = $1`

	var disbursement domain.BnplMerchantDisbursement
	err := r.queryRowContext(ctx, false, query, loanID).Scan(
		&disbursement.ID, &disbursement.LoanID, &disbursement.MerchantID, &disbursement.Currency,
		&disbursement.AmountMinor, &disbursement.Status, &disbursement.IdempotencyKey,
		&disbursement.ProviderRef, &disbursement.FailureReason, &disbursement.CreatedAt,
		&disbursement.PaidAt, &disbursement.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &disbursement, nil
}

func (r *postgresBnplRepository) UpdateDisbursement(ctx context.Context, disbursement *domain.BnplMerchantDisbursement) error {
	query := `UPDATE bnpl_merchant_disbursements SET status = $2, provider_ref = $3, failure_reason = $4,
		paid_at = $5, updated_at = $6 WHERE id = $1`
	result, err := r.execContext(ctx, query, disbursement.ID, disbursement.Status,
		nullableString(disbursement.ProviderRef), nullableString(disbursement.FailureReason),
		disbursement.PaidAt, disbursement.UpdatedAt)
	if err != nil {
		return fmt.Errorf("update bnpl disbursement: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *postgresBnplRepository) CreateDunningEvent(ctx context.Context, event *domain.BnplDunningEvent) error {
	query := `INSERT INTO bnpl_dunning_events (id, loan_id, installment_id, stage, action, status, reason, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	_, err := r.execContext(ctx, query, event.ID, event.LoanID, event.InstallmentID, event.Stage,
		event.Action, event.Status, nullableString(event.Reason), event.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert bnpl dunning event: %w", err)
	}
	return nil
}

func (r *postgresBnplRepository) ListDunningEvents(ctx context.Context, loanID uuid.UUID) ([]domain.BnplDunningEvent, error) {
	query := `SELECT id, loan_id, installment_id, stage, action, status, COALESCE(reason, ''), created_at
		FROM bnpl_dunning_events WHERE loan_id = $1 ORDER BY created_at ASC`

	rows, err := r.queryContext(ctx, false, query, loanID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var events []domain.BnplDunningEvent
	for rows.Next() {
		var event domain.BnplDunningEvent
		if err := rows.Scan(&event.ID, &event.LoanID, &event.InstallmentID, &event.Stage,
			&event.Action, &event.Status, &event.Reason, &event.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}
