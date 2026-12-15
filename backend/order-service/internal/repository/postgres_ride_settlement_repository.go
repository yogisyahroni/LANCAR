package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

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
	// IncentiveHeldIDR is the gross subsidy RH-016 withheld at offer time
	// (driver_offer_snapshots.incentive_held_idr). Non-zero means the offer was
	// held, so IncentiveFromPromoIDR is zero and the journal must carry no
	// incentive leg. The amount itself is only used to word the held statement
	// row and never reaches the journal.
	IncentiveHeldIDR int64
	// InsurancePremiumIDR is orders.insurance_premium_minor, the passenger
	// insurance premium charged on this ride. Zero until RH-015's product is
	// active, and zero journals no premium leg.
	InsurancePremiumIDR int64
	// VehicleTypeTarget is the ride class from the order (MOTOR or CAR). It is read
	// from orders rather than the snapshot because the snapshot has no class column,
	// and it is needed to apply the motorcycle-only commission ceiling.
	VehicleTypeTarget string
	// WaitingFeeIDR is orders.waiting_prepaid_idr: the waiting block the passenger
	// already paid up front when the order was created (F5).
	//
	// It is read from the order, not the snapshot, because the block is bought
	// before any driver exists — snapshot time is far too early for it. Without
	// this the money would sit charged but unpaid: the passenger pays for waiting,
	// the driver performs it, and nobody credits them.
	WaitingFeeIDR int64
}

// driverPayoutTotalIDR adalah uang yang benar-benar dikreditkan ke driver.
//
// Payout pada snapshot sengaja TIDAK memuat biaya tunggu: snapshot ditulis saat
// penawaran, jauh sebelum penumpang bisa membeli blok tunggu. Kalau angka itu
// dipakai apa adanya, penumpang membayar untuk menunggu dan driver menjalankannya
// tanpa pernah menerima uangnya — uangnya tertahan di tengah tanpa pemilik.
func (s rideSettlementSnapshot) driverPayoutTotalIDR() int64 {
	return s.DriverNetPayoutIDR + s.WaitingFeeIDR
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
// holdIncentive comes from the snapshot's incentive_held_idr column. It is not
// inferred from a zero incentive any more: RH-029 needs to tell "the offer never
// earned one" apart from "one was earned and withheld", and only the second writes
// a held statement row.
func buildRideSettlementLedgerEntries(
	fareIDR, commissionIDR, driverPayoutIDR, incentiveFromPromoIDR, insurancePremiumIDR, waitingFeeIDR int64,
	holdIncentive bool,
	currency string,
	currencyMinorUnit int,
) ([]domain.LedgerEntry, error) {
	legs, err := domain.BuildRideSettlementLegs(domain.RideSettlementAmounts{
		FareIDR:               fareIDR,
		CommissionIDR:         commissionIDR,
		DriverPayoutIDR:       driverPayoutIDR,
		IncentiveFromPromoIDR: incentiveFromPromoIDR,
		InsurancePremiumIDR:   insurancePremiumIDR,
		// F5: uang tunggu punya barisnya sendiri di jurnal supaya rekonsiliasi
		// dapat melihat berapa banyak yang dibayar penumpang untuk menunggu,
		// terpisah dari tarif perjalanan.
		WaitingFeeIDR: waitingFeeIDR,
	}, holdIncentive)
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
		       s.driver_net_payout_idr, s.incentive_from_promo_idr, s.incentive_held_idr,
		       COALESCE(o.insurance_premium_minor, 0),
		       COALESCE(o.vehicle_type_target, ''),
		       COALESCE(o.waiting_prepaid_idr, 0)
		  FROM driver_offer_snapshots s
		  JOIN orders o ON o.id = s.order_id
		 WHERE s.order_id = $1 AND s.status = 'finalized'
		 ORDER BY s.offer_seq DESC
		 LIMIT 1`, order.ID).Scan(
		&snapshot.OrderID, &snapshot.DriverID, &snapshot.OfferSeq, &snapshot.DispatchMode,
		&snapshot.FareIDR, &snapshot.CommissionIDR, &snapshot.DriverNetPayoutIDR,
		&snapshot.IncentiveFromPromoIDR, &snapshot.IncentiveHeldIDR,
		&snapshot.InsurancePremiumIDR, &snapshot.VehicleTypeTarget, &snapshot.WaitingFeeIDR,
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
		snapshot.IncentiveFromPromoIDR < 0 || snapshot.IncentiveHeldIDR < 0 ||
		snapshot.WaitingFeeIDR < 0 {
		return uuid.Nil, fmt.Errorf("ride settlement snapshot has negative amounts for order %s: %w", order.ID, domain.ErrTransitionLedgerRequired)
	}
	// A held subsidy is zero by construction at dispatch. Both together would
	// mean the hold was both booked and withheld, so refuse instead of guessing
	// which line the driver was promised.
	holdIncentive := snapshot.IncentiveHeldIDR > 0
	if holdIncentive && snapshot.IncentiveFromPromoIDR > 0 {
		return uuid.Nil, fmt.Errorf("ride settlement snapshot for order %s both holds and books an incentive: %w", order.ID, domain.ErrTransitionLedgerRequired)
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
	// There is now an explicit hold column (incentive_held_idr), so the held case
	// is read rather than inferred from a zero subsidy. The two must agree: a
	// hold records the subsidy that was earned, and dispatch zeroes the bookable
	// amount in the same offer, so a held snapshot with a positive incentive is a
	// corrupted row and is rejected above.
	entries, err := buildRideSettlementLedgerEntries(
		snapshot.FareIDR,
		snapshot.CommissionIDR,
		snapshot.DriverNetPayoutIDR+snapshot.WaitingFeeIDR,
		snapshot.IncentiveFromPromoIDR,
		snapshot.InsurancePremiumIDR,
		snapshot.WaitingFeeIDR,
		holdIncentive,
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
		"waiting_fee_idr":            snapshot.WaitingFeeIDR,
		"driver_total_credited_idr":  snapshot.driverPayoutTotalIDR(),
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

	if err := writeRideSettlementEarnings(ctx, tx, snapshot, journalID, order.ID); err != nil {
		return uuid.Nil, err
	}

	if snapshot.driverPayoutTotalIDR() > 0 {
		if err := creditRideDriverWallet(ctx, tx, snapshot, journalID, order.ID); err != nil {
			return uuid.Nil, err
		}
	}
	return journalID, nil
}

// writeRideSettlementEarnings mirrors the settled journal into the courier
// earnings statement, which is what the courier app reads. The journal is the
// money truth; this row is the driver-facing projection of the same
// transaction, so both are written inside one settlement and a replay cannot
// duplicate them. A held incentive is written as a non-withdrawable credit: it
// must be visible as "ditahan" without entering the spendable balance.
func writeRideSettlementEarnings(ctx context.Context, tx *sql.Tx, snapshot rideSettlementSnapshot, journalID uuid.UUID, orderID string) error {
	if snapshot.driverPayoutTotalIDR() <= 0 && snapshot.IncentiveHeldIDR <= 0 {
		return nil
	}

	// driver_offer_snapshots.driver_id can hold either courier_profiles.id or
	// users.id depending on who created the offer; courier_earnings_ledger only
	// accepts users.id, so resolve once and keep the value the caller sent.
	const resolveCourier = `COALESCE((SELECT cp.user_id FROM courier_profiles cp WHERE cp.id = $1), $1::uuid)`

	if snapshot.driverPayoutTotalIDR() > 0 {
		components, err := json.Marshal(map[string]any{
			"estimated_total_idr":     snapshot.driverPayoutTotalIDR(),
			"fare_idr":                snapshot.FareIDR,
			"platform_commission_idr": snapshot.CommissionIDR,
			"promo_incentive_idr":     snapshot.IncentiveFromPromoIDR,
			"insurance_premium_idr":   snapshot.InsurancePremiumIDR,
			// F5: ditampilkan terpisah supaya driver melihat bahwa sebagian
			// pendapatannya adalah bayaran menunggu, bukan tarif perjalanan.
			"waiting_fee_idr": snapshot.WaitingFeeIDR,
		})
		if err != nil {
			return fmt.Errorf("encode ride earning components: %w", err)
		}
		metadata, err := json.Marshal(map[string]any{
			"source":             "ride_settled",
			"journal_id":         journalID.String(),
			"earning_components": json.RawMessage(components),
			"credited_at":        time.Now().UTC().Format(time.RFC3339),
		})
		if err != nil {
			return fmt.Errorf("encode ride earning metadata: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO courier_earnings_ledger (
				courier_id, order_id, source, direction, amount_idr, amount_minor,
				settlement_status, transaction_type, description, metadata)
			SELECT `+resolveCourier+`, $2, 'delivery', 'credit', $3::int, $3::bigint,
				'available', 'earning_credit',
				'Pendapatan perjalanan ride sesuai settlement snapshot', $4::jsonb
			WHERE NOT EXISTS (
				SELECT 1 FROM courier_earnings_ledger cel
				WHERE cel.order_id = $2
				  AND cel.courier_id = `+resolveCourier+`
				  AND cel.source = 'delivery'
				  AND cel.direction = 'credit'
				  AND COALESCE(cel.transaction_type, 'earning_credit') = 'earning_credit'
			)`,
			snapshot.DriverID, orderID, snapshot.driverPayoutTotalIDR(), string(metadata)); err != nil {
			return fmt.Errorf("write ride earning statement row: %w", err)
		}
	}

	if snapshot.IncentiveHeldIDR > 0 {
		metadata, err := json.Marshal(map[string]any{
			"source":         "ride_settled",
			"journal_id":     journalID.String(),
			"balance_bucket": "promotional",
			"withdrawable":   false,
			"held_reason":    "fraud_review",
			"held_idr":       snapshot.IncentiveHeldIDR,
		})
		if err != nil {
			return fmt.Errorf("encode held ride incentive metadata: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO courier_earnings_ledger (
				courier_id, order_id, source, direction, amount_idr, amount_minor,
				settlement_status, transaction_type, description, metadata)
			SELECT `+resolveCourier+`, $2, 'incentive', 'credit', $3::int, $3::bigint,
				'held', 'earning_credit',
				'Insentif pickup ditahan untuk tinjauan anti-kecurangan', $4::jsonb
			WHERE NOT EXISTS (
				SELECT 1 FROM courier_earnings_ledger cel
				WHERE cel.order_id = $2
				  AND cel.courier_id = `+resolveCourier+`
				  AND cel.source = 'incentive'
				  AND cel.direction = 'credit'
			)`,
			snapshot.DriverID, orderID, snapshot.IncentiveHeldIDR, string(metadata)); err != nil {
			return fmt.Errorf("write held ride incentive statement row: %w", err)
		}
	}
	return nil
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
		 WHERE id = $2`, snapshot.driverPayoutTotalIDR(), walletID); err != nil {
		return fmt.Errorf("credit ride driver wallet: %w", err)
	}

	metadata, _ := json.Marshal(map[string]any{
		"order_id":        orderID,
		"offer_seq":       snapshot.OfferSeq,
		"dispatch_mode":   snapshot.DispatchMode,
		"journal_id":      journalID.String(),
		"commission_idr":  snapshot.CommissionIDR,
		"promo_idr":       snapshot.IncentiveFromPromoIDR,
		"waiting_fee_idr": snapshot.WaitingFeeIDR,
	})
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO courier_wallet_transactions (wallet_id, type, amount, fee, status, reference_id, metadata)
		VALUES ($1, 'ADJUSTMENT', $2, 0, 'COMPLETED', $3, $4)`,
		walletID, snapshot.driverPayoutTotalIDR(), "ride-settle:"+orderID, metadata); err != nil {
		return fmt.Errorf("write ride driver wallet transaction: %w", err)
	}
	return nil
}
