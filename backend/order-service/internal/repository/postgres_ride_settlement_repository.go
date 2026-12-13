package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// rideSettlementSnapshot is the subset of a finalized offer snapshot that the
// settlement journal and the driver wallet need. The numbers are read, never
// recomputed, so the app, the snapshot and the journal cannot drift apart.
type rideSettlementSnapshot struct {
	OrderID               string
	DriverID              string
	OfferSeq              int
	DispatchMode          string
	FareIDR               int64
	CommissionIDR         int64
	DriverNetPayoutIDR    int64
	IncentiveFromPromoIDR int64
	// InsurancePremiumIDR is orders.insurance_premium_minor, the passenger
	// insurance premium charged on this ride. Zero until RH-015's product is
	// active, and zero journals no premium leg.
	InsurancePremiumIDR int64
	// VehicleTypeTarget is the ride class from the order (MOTOR or CAR). It is read
	// from orders rather than the snapshot because the snapshot has no class column,
	// and it is needed to apply the motorcycle-only commission ceiling.
	VehicleTypeTarget string
}

// buildRideSettlementLedgerEntries builds the journal legs for one ride settlement.
//
// The money split itself belongs to domain.BuildRideSettlementLegs, which owns
// the RH-016 AC3 rule: when the incentive is held the leg is absent rather than
// booked and netted elsewhere, and the payout must equal fare − commission (plus
// the incentive when it is booked). This function exists only to translate that
// result into the repository's currency fields, so there is exactly one place
// that decides which accounts move and how much.
//
// holdIncentive is derived from the amount: dispatch zeroes the subsidy before
// the snapshot is written when RH-016 holds it, so a zero incentive is the held
// case. A non-zero amount is bookable.
func buildRideSettlementLedgerEntries(
	fareIDR, commissionIDR, driverPayoutIDR, incentiveFromPromoIDR, insurancePremiumIDR int64,
	currency string,
	currencyMinorUnit int,
) ([]domain.LedgerEntry, error) {
	legs, err := domain.BuildRideSettlementLegs(domain.RideSettlementAmounts{
		FareIDR:               fareIDR,
		CommissionIDR:         commissionIDR,
		DriverPayoutIDR:       driverPayoutIDR,
		IncentiveFromPromoIDR: incentiveFromPromoIDR,
		InsurancePremiumIDR:   insurancePremiumIDR,
	}, incentiveFromPromoIDR == 0)
	if err != nil {
		return nil, err
	}

	entries := make([]domain.LedgerEntry, 0, len(legs))
	for _, leg := range legs {
		entries = append(entries, domain.LedgerEntry{
			AccountName:       leg.AccountName,
			Currency:          currency,
			CurrencyMinorUnit: currencyMinorUnit,
			DebitMinor:        leg.DebitMinor,
			CreditMinor:       leg.CreditMinor,
			DebitIDR:          legacyLedgerAmount(currency, leg.DebitMinor),
			CreditIDR:         legacyLedgerAmount(currency, leg.CreditMinor),
		})
	}
	return entries, nil
}

// insertRideSettlementLedger books one balanced journal per completed ride and
// credits the driver wallet in the same transaction. The offer snapshot is the
// source of every number: a completed ride without a finalized snapshot is
// rejected instead of settling a fare nobody agreed to.
func insertRideSettlementLedger(ctx context.Context, tx *sql.Tx, order lockedOrderTransition, request domain.OrderTransitionRequest) (uuid.UUID, error) {
	var snapshot rideSettlementSnapshot
	err := tx.QueryRowContext(ctx, `
		SELECT s.order_id::text, s.driver_id::text, s.offer_seq, s.dispatch_mode,
		       s.fare_amount_idr, s.platform_commission_amount_idr,
		       s.driver_net_payout_idr, s.incentive_from_promo_idr,
		       COALESCE(o.insurance_premium_minor, 0),
		       COALESCE(o.vehicle_type_target, '')
		  FROM driver_offer_snapshots s
		  JOIN orders o ON o.id = s.order_id
		 WHERE s.order_id = $1 AND s.status = 'finalized'
		 ORDER BY s.offer_seq DESC
		 LIMIT 1`, order.ID).Scan(
		&snapshot.OrderID, &snapshot.DriverID, &snapshot.OfferSeq, &snapshot.DispatchMode,
		&snapshot.FareIDR, &snapshot.CommissionIDR, &snapshot.DriverNetPayoutIDR,
		&snapshot.IncentiveFromPromoIDR, &snapshot.InsurancePremiumIDR, &snapshot.VehicleTypeTarget,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("ride settlement requires a finalized offer snapshot for order %s: %w", order.ID, domain.ErrTransitionLedgerRequired)
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("load ride offer snapshot: %w", err)
	}
	if snapshot.FareIDR <= 0 {
		return uuid.Nil, fmt.Errorf("ride settlement fare must be positive for order %s: %w", order.ID, domain.ErrTransitionLedgerRequired)
	}
	if snapshot.CommissionIDR < 0 || snapshot.DriverNetPayoutIDR < 0 ||
		snapshot.IncentiveFromPromoIDR < 0 {
		return uuid.Nil, fmt.Errorf("ride settlement snapshot has negative amounts for order %s: %w", order.ID, domain.ErrTransitionLedgerRequired)
	}
	// fare + promo = driver payout + commission. Enforced here as well as in the
	// snapshot validator so a hand-edited row can never book an unbalanced journal.
	if snapshot.FareIDR+snapshot.IncentiveFromPromoIDR != snapshot.DriverNetPayoutIDR+snapshot.CommissionIDR {
		return uuid.Nil, fmt.Errorf("ride settlement snapshot does not balance for order %s: %w", order.ID, domain.ErrTransitionLedgerRequired)
	}

	// L1 / Perpres 27/2026 Pasal 12: the platform fee for a motorcycle ride may not
	// exceed 8% of the total Biaya Jasa Layanan Transportasi. This is the second
	// enforcement layer, independent of the publish-time policy check on purpose:
	// the snapshot is a stored row that can predate a policy change or be altered
	// outside the admin console, and money must not move on it either way.
	//
	// Scoped to MOTOR because L2 keeps cars outside the Perpres cap. Applying the
	// ceiling fleet-wide would refuse a lawful car commission and break that
	// vertical on the first rate above 8%.
	//
	// FareIDR is the customer total from rideSplitFare, which already includes the
	// application fee, so the comparison is commission against total.
	if strings.EqualFold(strings.TrimSpace(snapshot.VehicleTypeTarget), domain.RideVehicleMotor) {
		if err := domain.ValidateRideCommissionCeilingOfTotal(snapshot.FareIDR, snapshot.CommissionIDR); err != nil {
			return uuid.Nil, fmt.Errorf("ride settlement for order %s: %w", order.ID, err)
		}
	}

	currency := strings.ToUpper(strings.TrimSpace(order.Currency))
	if currency == "" {
		currency = "IDR"
	}
	currencyMinorUnit := order.CurrencyMinorUnit
	if currency == "IDR" {
		currencyMinorUnit = 0
	}

	// RH-016 AC3: the leg split comes from domain.BuildRideSettlementLegs rather
	// than four inline appends. The builder is what carries the rule that a held
	// incentive is absent from the journal instead of netted off elsewhere, and
	// inline construction here would silently bypass it — the rule would be a
	// tested library rather than enforced behaviour. The builder also asserts
	// that the payout agrees with fare − commission (plus incentive when it is
	// booked), so an inconsistent snapshot fails instead of producing an
	// unbalanced journal.
	//
	// There is no hold column on driver_offer_snapshots: dispatch zeroes the
	// subsidy before the snapshot is written when RH-016 holds it, so a zero
	// incentive is exactly the held case here. Passing that through keeps the
	// journal's payout assertion equivalent to the pre-refactor behaviour while
	// restoring the single source of truth for the split.
	entries, err := buildRideSettlementLedgerEntries(
		snapshot.FareIDR,
		snapshot.CommissionIDR,
		snapshot.DriverNetPayoutIDR,
		snapshot.IncentiveFromPromoIDR,
		snapshot.InsurancePremiumIDR,
		currency,
		currencyMinorUnit,
	)
	if err != nil {
		return uuid.Nil, fmt.Errorf("ride settlement legs for order %s: %w", order.ID, domain.ErrTransitionLedgerRequired)
	}
	if err := domain.ValidateLedgerEntries(entries); err != nil {
		return uuid.Nil, fmt.Errorf("validate ride settlement ledger: %w", err)
	}

	key := "settle:" + order.ID
	var journalID uuid.UUID
	err = tx.QueryRowContext(ctx, `SELECT id FROM ledger_journals WHERE idempotency_key = $1 FOR UPDATE`, key).Scan(&journalID)
	switch {
	case err == nil:
		// Journal already booked. The wallet was credited in the same
		// transaction that wrote it, so a replay must not credit again.
		return journalID, nil
	case !errors.Is(err, sql.ErrNoRows):
		return uuid.Nil, fmt.Errorf("check ride settlement idempotency: %w", err)
	}

	metadata, _ := json.Marshal(map[string]any{
		"order_id":                   order.ID,
		"driver_id":                  snapshot.DriverID,
		"offer_seq":                  snapshot.OfferSeq,
		"dispatch_mode":              snapshot.DispatchMode,
		"transition_idempotency_key": request.IdempotencyKey,
		"fare_idr":                   snapshot.FareIDR,
		"platform_commission_idr":    snapshot.CommissionIDR,
		"driver_net_payout_idr":      snapshot.DriverNetPayoutIDR,
		"promo_incentive_idr":        snapshot.IncentiveFromPromoIDR,
		"insurance_premium_idr":      snapshot.InsurancePremiumIDR,
	})
	err = tx.QueryRowContext(ctx, `
		INSERT INTO ledger_journals
			(journal_type, reference_type, reference_id, idempotency_key, reason, metadata, created_by, actor_role, currency_code, currency_minor_unit)
		VALUES ('ride_settled', 'order', $1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`, order.ID, key, "Ride fare settlement and driver payout accrual", metadata,
		request.ActorID, string(request.Actor), currency, currencyMinorUnit).Scan(&journalID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("write ride settlement journal: %w", err)
	}
	for _, entry := range entries {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ledger_entries (journal_id, account_name, currency_code, currency_minor_unit, debit_minor, credit_minor, debit_idr, credit_idr)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, journalID, entry.AccountName, entry.Currency, entry.CurrencyMinorUnit, entry.DebitMinor, entry.CreditMinor, entry.DebitIDR, entry.CreditIDR); err != nil {
			return uuid.Nil, fmt.Errorf("write ride settlement ledger entry: %w", err)
		}
	}

	if snapshot.DriverNetPayoutIDR > 0 {
		if err := creditRideDriverWallet(ctx, tx, snapshot, journalID, order.ID); err != nil {
			return uuid.Nil, err
		}
	}
	return journalID, nil
}

// creditRideDriverWallet moves the driver balance inside the settlement
// transaction. The advisory lock serializes concurrent settlements for one
// driver so a first-time wallet is created once, not twice.
func creditRideDriverWallet(ctx context.Context, tx *sql.Tx, snapshot rideSettlementSnapshot, journalID uuid.UUID, orderID string) error {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "ride-wallet:"+snapshot.DriverID); err != nil {
		return fmt.Errorf("lock ride driver wallet: %w", err)
	}

	var walletID uuid.UUID
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM courier_wallets
		 WHERE courier_id = $1
		 ORDER BY created_at ASC
		 LIMIT 1
		 FOR UPDATE`, snapshot.DriverID).Scan(&walletID)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `
			INSERT INTO courier_wallets (courier_id) VALUES ($1)
			RETURNING id`, snapshot.DriverID).Scan(&walletID)
		if err != nil {
			return fmt.Errorf("create ride driver wallet: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("lock ride driver wallet row: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE courier_wallets
		   SET balance = balance + $1, version = version + 1, updated_at = NOW()
		 WHERE id = $2`, snapshot.DriverNetPayoutIDR, walletID); err != nil {
		return fmt.Errorf("credit ride driver wallet: %w", err)
	}

	metadata, _ := json.Marshal(map[string]any{
		"order_id":       orderID,
		"offer_seq":      snapshot.OfferSeq,
		"dispatch_mode":  snapshot.DispatchMode,
		"journal_id":     journalID.String(),
		"commission_idr": snapshot.CommissionIDR,
		"promo_idr":      snapshot.IncentiveFromPromoIDR,
	})
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO courier_wallet_transactions (wallet_id, type, amount, fee, status, reference_id, metadata)
		VALUES ($1, 'ADJUSTMENT', $2, 0, 'COMPLETED', $3, $4)`,
		walletID, snapshot.DriverNetPayoutIDR, "ride-settle:"+orderID, metadata); err != nil {
		return fmt.Errorf("write ride driver wallet transaction: %w", err)
	}
	return nil
}
