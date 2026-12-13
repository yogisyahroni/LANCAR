package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/telemetry"
	"time"

	"github.com/google/uuid"
)

type lockedOrderTransition struct {
	ID                string
	CustomerID        string
	Status            domain.OrderStatus
	ServiceCategory   string
	Model             string
	ServiceSubType    string
	LogisticsProvider string
	StateVersion      int64
	Currency          string
	CurrencyMinorUnit int
	BasePriceMinor    int64
	VolumetricMinor   int64
	DynamicPriceMinor int64
	TotalPriceMinor   int64
	BasePriceIDR      int64
	VolumetricIDR     int64
	DynamicPriceIDR   int64
	TotalPriceIDR     int64
	BatchID           sql.NullString
	// RH-011 boarding PIN state for ride orders.
	BoardingPINHash        sql.NullString
	BoardingPINAttempts    int
	BoardingPINLockedUntil sql.NullTime
}

func legacyLedgerAmount(currency string, amount int64) int64 {
	if currency == "IDR" {
		return amount
	}
	return 0
}

// TransitionOrder is the only repository write path that combines an order
// lifecycle mutation with its audit event, optional proof, and delivery ledger
// effect. The row lock serializes competing actors; the idempotency index makes
// retries safe across service instances.
func (r *postgresRepo) TransitionOrder(ctx context.Context, request domain.OrderTransitionRequest) (domain.OrderTransitionResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.OrderTransitionResult{}, fmt.Errorf("begin order transition: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := r.transitionOrderTx(ctx, tx, request)
	if err != nil {
		return domain.OrderTransitionResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.OrderTransitionResult{}, fmt.Errorf("commit order transition: %w", err)
	}
	return result, nil
}

// TransitionOrderBatch applies every transition inside one transaction so a
// batch accept is all-or-nothing: a failure on any order rolls the whole batch
// back instead of leaving half the orders accepted.
func (r *postgresRepo) TransitionOrderBatch(ctx context.Context, requests []domain.OrderTransitionRequest) ([]domain.OrderTransitionResult, error) {
	if len(requests) == 0 {
		return nil, nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin order transition batch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	results := make([]domain.OrderTransitionResult, 0, len(requests))
	for _, request := range requests {
		result, err := r.transitionOrderTx(ctx, tx, request)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit order transition batch: %w", err)
	}
	return results, nil
}

func (r *postgresRepo) transitionOrderTx(ctx context.Context, tx *sql.Tx, request domain.OrderTransitionRequest) (domain.OrderTransitionResult, error) {
	request = request.Normalized()
	if request.OrderID == "" {
		return domain.OrderTransitionResult{}, fmt.Errorf("order id is required")
	}
	if request.TargetStatus == "" {
		return domain.OrderTransitionResult{}, fmt.Errorf("target status is required")
	}
	if request.Actor == "" {
		return domain.OrderTransitionResult{}, fmt.Errorf("actor is required")
	}

	// Explicit transport/provider keys are checked before locking the order.
	// The same check is repeated after the order lock for the concurrent case.
	if request.IdempotencyKey != "" {
		if replay, found, err := findTransitionReplay(ctx, tx, request.IdempotencyKey); err != nil {
			return domain.OrderTransitionResult{}, err
		} else if found {
			return replay, nil
		}
	}

	var order lockedOrderTransition
	err := tx.QueryRowContext(ctx, `
		SELECT id::text, COALESCE(customer_id::text, ''), status,
		       COALESCE(service_category, ''), COALESCE(model, ''),
		       COALESCE(service_sub_type, ''), COALESCE(logistics_provider, ''),
		       COALESCE(state_version, 1), COALESCE(currency_code, 'IDR'), COALESCE(currency_minor_unit, 0),
		       COALESCE(base_price_minor, 0), COALESCE(volumetric_surcharge_minor, 0),
		       COALESCE(dynamic_price_minor, 0), COALESCE(total_price_minor, 0),
		       COALESCE(base_price_idr, 0),
		       COALESCE(volumetric_surcharge_idr, 0), COALESCE(dynamic_price_idr, 0),
		       COALESCE(total_price_idr, 0), batch_id::text,
		       COALESCE(boarding_pin_hash, ''), COALESCE(boarding_pin_attempts, 0), boarding_pin_locked_until
		  FROM orders
		 WHERE id = $1
		 FOR UPDATE`, request.OrderID).Scan(
		&order.ID, &order.CustomerID, &order.Status, &order.ServiceCategory,
		&order.Model, &order.ServiceSubType, &order.LogisticsProvider,
		&order.StateVersion, &order.Currency, &order.CurrencyMinorUnit,
		&order.BasePriceMinor, &order.VolumetricMinor, &order.DynamicPriceMinor, &order.TotalPriceMinor,
		&order.BasePriceIDR, &order.VolumetricIDR,
		&order.DynamicPriceIDR, &order.TotalPriceIDR, &order.BatchID,
		&order.BoardingPINHash, &order.BoardingPINAttempts, &order.BoardingPINLockedUntil,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OrderTransitionResult{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.OrderTransitionResult{}, fmt.Errorf("lock order for transition: %w", err)
	}

	if request.IdempotencyKey != "" {
		if replay, found, err := findTransitionReplay(ctx, tx, request.IdempotencyKey); err != nil {
			return domain.OrderTransitionResult{}, err
		} else if found {
			return replay, nil
		}
	} else {
		request.IdempotencyKey = fmt.Sprintf("order-transition:%s:%d:%s:%s", order.ID, order.StateVersion, request.Actor, request.TargetStatus)
	}

	result := domain.OrderTransitionResult{
		OrderID:        order.ID,
		PreviousStatus: order.Status,
		Status:         order.Status,
		StateVersion:   order.StateVersion,
	}
	if order.Status == request.TargetStatus {
		return result, nil
	}

	category := domain.CanonicalServiceCategory(order.ServiceCategory)
	if category == "" {
		legacy := &domain.Order{Model: order.Model, ServiceSubType: order.ServiceSubType, LogisticsProvider: order.LogisticsProvider}
		legacy.ApplyCanonicalOrderContract()
		if legacy.ServiceCategory != "" {
			category = domain.CanonicalServiceCategory(legacy.ServiceCategory)
		}
	}
	if err := domain.ValidateOrderTransition(order.Status, request.TargetStatus, request.Actor, category); err != nil {
		return domain.OrderTransitionResult{}, err
	}
	if request.Actor == domain.OrderActorAdmin && request.Reason == "" {
		return domain.OrderTransitionResult{}, domain.ErrAdminOverrideReasonRequired
	}
	if request.TargetStatus == domain.StatusCancelled && request.Reason == "" {
		request.Reason = "Order cancelled by " + string(request.Actor)
	}
	if request.Proof != nil && request.Proof.HandoffToken != "" {
		stage := domain.HandoffStageDelivery
		if request.Proof.ScanType == "pickup" {
			stage = domain.HandoffStagePickup
		}
		if err := r.consumeHandoffTokenForTransition(ctx, tx, request.Proof.HandoffToken, order.ID, request.ActorID, stage, time.Now().UTC()); err != nil {
			return domain.OrderTransitionResult{}, fmt.Errorf("handoff verification failed: %w", err)
		}
	}

	if request.TargetStatus == domain.StatusDelivered {
		if err := validateDeliveredProof(ctx, tx, order.ID, request); err != nil {
			return domain.OrderTransitionResult{}, err
		}
	}

	// RH-011: PIN naik gate — the courier driver_arrived -> on_trip edge for
	// ride orders is only passable with the customer's boarding PIN. Verified
	// inside the same transaction; the plaintext is never persisted or logged.
	// On a PIN failure the attempt bookkeeping must survive: the transaction is
	// committed (counters/signal only — the status never changed) before the
	// gate error is returned, otherwise the deferred rollback would erase the
	// evidence of repeated wrong PINs.
	if category == domain.CanonicalRideHailing &&
		request.TargetStatus == domain.StatusOnTrip &&
		request.Actor == domain.OrderActorCourier {
		if err := r.verifyBoardingPINForTransition(ctx, tx, order, request); err != nil {
			if isBoardingPINGateError(err) {
				if commitErr := tx.Commit(); commitErr == nil {
					return domain.OrderTransitionResult{}, err
				}
				return domain.OrderTransitionResult{}, err
			}
			return domain.OrderTransitionResult{}, err
		}
	}

	// RH-011: share-trip tokens are read-only windows into a live trip; they
	// must die the moment the trip completes (or is cancelled), not at their
	// original TTL.
	if category == domain.CanonicalRideHailing &&
		(request.TargetStatus == domain.StatusCompleted || request.TargetStatus == domain.StatusCancelledByDriver || request.TargetStatus == domain.StatusCancelledByCustomer) {
		if _, err := tx.ExecContext(ctx,
			`UPDATE safety_share_tokens SET expires_at = LEAST(expires_at, NOW())
			 WHERE order_id = $1 AND revoked_at IS NULL`, order.ID); err != nil {
			return domain.OrderTransitionResult{}, fmt.Errorf("expire safety share tokens: %w", err)
		}
	}
	if request.Proof != nil {
		proofID, err := insertTransitionProof(ctx, tx, order.ID, request)
		if err != nil {
			return domain.OrderTransitionResult{}, err
		}
		result.ProofID = proofID
	}

	var stateVersion int64
	var statusUpdateQuery string
	var statusUpdateArgs []any
	switch {
	case request.ClearDispatchExpiry:
		statusUpdateQuery = `
			UPDATE orders
			   SET status = $1,
			       dispatch_expiry = NULL,
			       updated_at = $2,
			       food_eta_actual_ready_at = CASE WHEN $4 = 'searching' AND service_sub_type = 'food_delivery' THEN COALESCE(food_eta_actual_ready_at, $2) ELSE food_eta_actual_ready_at END,
			       picked_up_at = CASE WHEN $4 = 'picked_up' AND service_sub_type = 'food_delivery' THEN COALESCE(picked_up_at, $2) ELSE picked_up_at END,
			       delivered_at = CASE WHEN $4 = 'delivered' AND service_sub_type = 'food_delivery' THEN COALESCE(delivered_at, $2) ELSE delivered_at END,
			       driver_arrived_at = CASE WHEN $4 = 'driver_arrived' THEN COALESCE(driver_arrived_at, $2) ELSE driver_arrived_at END,
			       assigned_at = CASE WHEN $4 = 'accepted' THEN COALESCE(assigned_at, $2) ELSE assigned_at END
			 WHERE id = $3
			RETURNING state_version`
		statusUpdateArgs = []any{request.TargetStatus, time.Now().UTC(), order.ID, string(request.TargetStatus)}
	default:
		statusUpdateQuery = `
			UPDATE orders
			   SET status = $1,
			       updated_at = $2,
			       food_eta_actual_ready_at = CASE WHEN $4 = 'searching' AND service_sub_type = 'food_delivery' THEN COALESCE(food_eta_actual_ready_at, $2) ELSE food_eta_actual_ready_at END,
			       picked_up_at = CASE WHEN $4 = 'picked_up' AND service_sub_type = 'food_delivery' THEN COALESCE(picked_up_at, $2) ELSE picked_up_at END,
			       delivered_at = CASE WHEN $4 = 'delivered' AND service_sub_type = 'food_delivery' THEN COALESCE(delivered_at, $2) ELSE delivered_at END,
			       driver_arrived_at = CASE WHEN $4 = 'driver_arrived' THEN COALESCE(driver_arrived_at, $2) ELSE driver_arrived_at END,
			       assigned_at = CASE WHEN $4 = 'accepted' THEN COALESCE(assigned_at, $2) ELSE assigned_at END
			 WHERE id = $3
			RETURNING state_version`
		statusUpdateArgs = []any{request.TargetStatus, time.Now().UTC(), order.ID, string(request.TargetStatus)}
	}
	err = tx.QueryRowContext(ctx, statusUpdateQuery, statusUpdateArgs...).Scan(&stateVersion)
	if err != nil {
		return domain.OrderTransitionResult{}, fmt.Errorf("commit order status: %w", err)
	}
	result.StateVersion = stateVersion
	result.Status = request.TargetStatus
	if request.CourierID != "" {
		// LEG-2026-001: the assignment must land on the execution leg. A missing
		// leg row used to turn this UPDATE into a silent no-op — the accept
		// reported success while the courier was recorded nowhere, which is how
		// RH-017's live test caught accepted rides no one owned. Fail loudly
		// instead: with the create-time leg this should be unreachable, so an
		// error here means the data or the caller is wrong.
		assignment, err := tx.ExecContext(ctx, `
			UPDATE order_legs
			   SET courier_id = $1,
			       status = 'assigned',
			       assigned_at = COALESCE(assigned_at, NOW()),
			       updated_at = NOW()
			 WHERE order_id = $2
			   AND status NOT IN ('delivered', 'completed', 'cancelled', 'failed', 'rejected')`, request.CourierID, order.ID)
		if err != nil {
			return domain.OrderTransitionResult{}, fmt.Errorf("persist courier assignment: %w", err)
		}
		if affected, _ := assignment.RowsAffected(); affected == 0 {
			return domain.OrderTransitionResult{}, fmt.Errorf("courier assignment has no execution leg to land on for order %s; refusing to report success without it", order.ID)
		}
	} else if request.ClearCourier {
		if _, err := tx.ExecContext(ctx, `
			UPDATE order_legs
			   SET courier_id = NULL, updated_at = NOW()
			 WHERE order_id = $1
			   AND status NOT IN ('delivered', 'completed', 'cancelled', 'failed', 'rejected')`, order.ID); err != nil {
			return domain.OrderTransitionResult{}, fmt.Errorf("clear courier assignment: %w", err)
		}
	}
	if request.TargetStatus == domain.StatusPreparing && request.PreparationMinutes > 0 {
		if _, err := tx.ExecContext(ctx, `
			UPDATE orders
			   SET merchant_accepted_at = NOW(),
			       food_ready_at = NOW() + ($1 * INTERVAL '1 minute')
			 WHERE id = $2`, request.PreparationMinutes, order.ID); err != nil {
			return domain.OrderTransitionResult{}, fmt.Errorf("persist food preparation timestamps: %w", err)
		}
	}
	if request.TargetStatus == domain.StatusCancelled && request.Reason != "" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE orders
			   SET cancellation_reason = $1, cancelled_at = NOW()
			 WHERE id = $2`, request.Reason, order.ID); err != nil {
			return domain.OrderTransitionResult{}, fmt.Errorf("persist cancellation reason: %w", err)
		}
		if request.RejectReason != "" {
			if _, err := tx.ExecContext(ctx, `
				UPDATE orders
				   SET reject_reason = $1
				 WHERE id = $2`, request.RejectReason, order.ID); err != nil {
				return domain.OrderTransitionResult{}, fmt.Errorf("persist rejection reason: %w", err)
			}
		}
	}

	if request.TargetStatus == domain.StatusDelivered || request.TargetStatus == domain.StatusCancelled {
		if _, err := tx.ExecContext(ctx, `
			UPDATE order_legs
			   SET status = $1, updated_at = NOW()
			 WHERE order_id = $2
			   AND status NOT IN ('delivered', 'completed', 'cancelled', 'failed', 'rejected')`, request.TargetStatus, order.ID); err != nil {
			return domain.OrderTransitionResult{}, fmt.Errorf("finalize order legs: %w", err)
		}
	}

	if request.TargetStatus == domain.StatusDelivered && category != "tambal_ban" {
		journalID, err := insertDeliveryLedger(ctx, tx, order, request)
		if err != nil {
			return domain.OrderTransitionResult{}, err
		}
		result.LedgerJournalID = &journalID
	}
	if category == domain.CanonicalRideHailing && request.TargetStatus == domain.StatusCompleted {
		journalID, err := insertRideSettlementLedger(ctx, tx, order, request)
		if err != nil {
			return domain.OrderTransitionResult{}, err
		}
		result.LedgerJournalID = &journalID
	}

	eventType := "order.transition"
	if request.Actor == domain.OrderActorAdmin {
		eventType = "order.admin_override"
	}
	message := request.EventMessage
	if message == "" {
		message = fmt.Sprintf("Order status updated to %s", request.TargetStatus)
	}
	metadata, _ := json.Marshal(map[string]any{
		"transition":                 true,
		"proof_reference":            request.ProofReference,
		"reject_reason":              request.RejectReason,
		"charge_cancellation_fee_to": request.ChargeCancellationFeeTo,
	})
	var eventID string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO order_events
			(order_id, user_id, event_type, description, created_at,
			 actor_id, actor_role, from_status, to_status, reason, idempotency_key, metadata)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8, $9, NULLIF($10, ''), $11, $12)
		RETURNING id::text`, order.ID, order.CustomerID, eventType, message,
		time.Now().UTC(), request.ActorID, string(request.Actor), string(order.Status),
		string(request.TargetStatus), request.Reason, request.IdempotencyKey, metadata).Scan(&eventID)
	if err != nil {
		return domain.OrderTransitionResult{}, fmt.Errorf("write order transition audit: %w", err)
	}
	result.AuditEventID = eventID
	result.Applied = true

	return result, nil
}

func findTransitionReplay(ctx context.Context, tx *sql.Tx, key string) (domain.OrderTransitionResult, bool, error) {
	var result domain.OrderTransitionResult
	err := tx.QueryRowContext(ctx, `
		SELECT order_id::text, COALESCE(from_status, ''), COALESCE(to_status, event_type),
		       COALESCE((SELECT state_version FROM orders WHERE id = order_events.order_id), 1),
		       id::text
		  FROM order_events
		 WHERE idempotency_key = $1
		 FOR UPDATE`, key).Scan(&result.OrderID, &result.PreviousStatus, &result.Status, &result.StateVersion, &result.AuditEventID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OrderTransitionResult{}, false, nil
	}
	if err != nil {
		return domain.OrderTransitionResult{}, false, fmt.Errorf("check transition idempotency: %w", err)
	}
	result.Applied = true
	result.Replayed = true
	return result, true, nil
}

func validateDeliveredProof(ctx context.Context, tx *sql.Tx, orderID string, request domain.OrderTransitionRequest) error {
	if request.ProofReference != "" {
		return nil
	}
	if request.Proof != nil {
		if request.Proof.ScanType != "delivered" {
			return domain.ErrTransitionProofRequired
		}
		if request.Proof.PhotoURL == nil || strings.TrimSpace(*request.Proof.PhotoURL) == "" {
			return domain.ErrTransitionProofRequired
		}
		return nil
	}
	var exists bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM package_scans
			 WHERE order_id = $1 AND scan_type = 'delivered'
			   AND NULLIF(BTRIM(photo_url), '') IS NOT NULL
		)`, orderID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check delivered proof: %w", err)
	}
	if !exists {
		return domain.ErrTransitionProofRequired
	}
	return nil
}

func insertTransitionProof(ctx context.Context, tx *sql.Tx, orderID string, request domain.OrderTransitionRequest) (string, error) {
	proof := request.Proof
	if proof.OrderID == "" {
		proof.OrderID = orderID
	}
	if proof.OrderID != orderID || proof.ScannedBy == "" || proof.ScanType == "" {
		return "", fmt.Errorf("invalid transition proof")
	}
	if _, err := uuid.Parse(proof.ScannedBy); err != nil {
		return "", fmt.Errorf("invalid transition proof actor: %w", err)
	}
	proofRole := proof.ScannedByRole
	if proofRole == "" {
		proofRole = string(request.Actor)
	}
	var id string
	err := tx.QueryRowContext(ctx, `
		INSERT INTO package_scans
			(order_id, scan_type, scanned_by, scanned_by_role, latitude, longitude, photo_url, bag_number, idempotency_key, scanned_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
		RETURNING id::text`, orderID, proof.ScanType, proof.ScannedBy, proofRole, proof.Latitude,
		proof.Longitude, proof.PhotoURL, proof.BagNumber, request.IdempotencyKey).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("write transition proof: %w", err)
	}
	proof.ID = id
	proof.RecordedAt = time.Now().UTC()
	return id, nil
}

func insertDeliveryLedger(ctx context.Context, tx *sql.Tx, order lockedOrderTransition, request domain.OrderTransitionRequest) (uuid.UUID, error) {
	currency := strings.ToUpper(strings.TrimSpace(order.Currency))
	if currency == "" {
		currency = "IDR"
	}
	currencyMinorUnit := order.CurrencyMinorUnit
	if currency == "IDR" {
		currencyMinorUnit = 0
	}
	gross := order.BasePriceMinor + order.VolumetricMinor + order.DynamicPriceMinor
	if gross <= 0 {
		gross = order.BasePriceIDR + order.VolumetricIDR + order.DynamicPriceIDR
	}
	if gross <= 0 {
		gross = order.TotalPriceMinor
	}
	if gross <= 0 {
		gross = order.TotalPriceIDR
	}
	if gross <= 0 {
		return uuid.Nil, domain.ErrTransitionLedgerRequired
	}
	courierMoney, err := domain.NewMoney(currency, gross)
	if err != nil {
		return uuid.Nil, fmt.Errorf("validate delivery ledger currency: %w", err)
	}
	if courierMoney.MinorUnit != currencyMinorUnit {
		return uuid.Nil, fmt.Errorf("delivery ledger currency minor unit mismatch: got %d, want %d", currencyMinorUnit, courierMoney.MinorUnit)
	}
	courierMoney, err = courierMoney.MultiplyPercent(80)
	if err != nil {
		return uuid.Nil, fmt.Errorf("calculate delivery courier payable: %w", err)
	}
	courierPayable := courierMoney.AmountMinor
	totalPrice := order.TotalPriceMinor
	if totalPrice <= 0 {
		totalPrice = order.TotalPriceIDR
	}
	promoDiscount := gross - totalPrice
	if promoDiscount < 0 {
		promoDiscount = 0
	}
	entries := []domain.LedgerEntry{
		{AccountName: "unearned_revenue", Currency: currency, CurrencyMinorUnit: currencyMinorUnit, DebitMinor: gross, DebitIDR: legacyLedgerAmount(currency, gross)},
		{AccountName: "delivery_revenue", Currency: currency, CurrencyMinorUnit: currencyMinorUnit, CreditMinor: gross, CreditIDR: legacyLedgerAmount(currency, gross)},
		{AccountName: "courier_payout_expense", Currency: currency, CurrencyMinorUnit: currencyMinorUnit, DebitMinor: courierPayable, DebitIDR: legacyLedgerAmount(currency, courierPayable)},
		{AccountName: "courier_payable", Currency: currency, CurrencyMinorUnit: currencyMinorUnit, CreditMinor: courierPayable, CreditIDR: legacyLedgerAmount(currency, courierPayable)},
	}
	if promoDiscount > 0 {
		entries = append(entries,
			domain.LedgerEntry{AccountName: "promo_subsidy_expense", Currency: currency, CurrencyMinorUnit: currencyMinorUnit, DebitMinor: promoDiscount, DebitIDR: legacyLedgerAmount(currency, promoDiscount)},
			domain.LedgerEntry{AccountName: "unearned_revenue", Currency: currency, CurrencyMinorUnit: currencyMinorUnit, CreditMinor: promoDiscount, CreditIDR: legacyLedgerAmount(currency, promoDiscount)})
	}
	if err := domain.ValidateLedgerEntries(entries); err != nil {
		return uuid.Nil, fmt.Errorf("validate delivery ledger: %w", err)
	}

	key := "LEDGER-DELIVERED-" + order.ID
	var journalID uuid.UUID
	err = tx.QueryRowContext(ctx, `SELECT id FROM ledger_journals WHERE idempotency_key = $1 FOR UPDATE`, key).Scan(&journalID)
	if errors.Is(err, sql.ErrNoRows) {
		metadata, _ := json.Marshal(map[string]any{
			"order_id":                   order.ID,
			"batch_id":                   order.BatchID.String,
			"transition_idempotency_key": request.IdempotencyKey,
		})
		err = tx.QueryRowContext(ctx, `
			INSERT INTO ledger_journals
				(journal_type, reference_type, reference_id, idempotency_key, reason, metadata, created_by, actor_role, currency_code, currency_minor_unit)
			VALUES ('order_delivered', 'order', $1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id`, order.ID, key, "Revenue recognition and courier payout accrual on delivery", metadata, request.ActorID, string(request.Actor), currency, currencyMinorUnit).Scan(&journalID)
		if err != nil {
			return uuid.Nil, fmt.Errorf("write delivery ledger journal: %w", err)
		}
		for _, entry := range entries {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO ledger_entries (journal_id, account_name, currency_code, currency_minor_unit, debit_minor, credit_minor, debit_idr, credit_idr)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, journalID, entry.AccountName, entry.Currency, entry.CurrencyMinorUnit, entry.DebitMinor, entry.CreditMinor, entry.DebitIDR, entry.CreditIDR); err != nil {
				return uuid.Nil, fmt.Errorf("write delivery ledger entry: %w", err)
			}
		}
	} else if err != nil {
		return uuid.Nil, fmt.Errorf("check delivery ledger idempotency: %w", err)
	}
	return journalID, nil
}

// verifyBoardingPINForTransition enforces the RH-011 boarding PIN gate on the
// driver_arrived -> on_trip edge. It must run inside the transition
// transaction so attempts, locking, and the state advance stay atomic.
// The plaintext PIN is never logged; only its HMAC hash is compared.
func (r *postgresRepo) verifyBoardingPINForTransition(ctx context.Context, tx *sql.Tx, order lockedOrderTransition, request domain.OrderTransitionRequest) error {
	if order.BoardingPINHash.String == "" {
		// A ride order without a PIN can never pass this edge: fail closed
		// instead of silently downgrading the safety gate.
		return domain.ErrBoardingPINRequired
	}
	if request.BoardingPIN == "" {
		return domain.ErrBoardingPINRequired
	}
	if order.BoardingPINLockedUntil.Valid && time.Now().UTC().Before(order.BoardingPINLockedUntil.Time) {
		return domain.ErrBoardingPINLocked
	}

	match, err := domain.VerifyBoardingPIN(request.BoardingPIN, order.BoardingPINHash.String)
	if err != nil {
		// Pepper misconfiguration must fail closed, never open the gate.
		return fmt.Errorf("boarding pin verify: %w", err)
	}
	if match {
		if _, err := tx.ExecContext(ctx,
			`UPDATE orders SET boarding_pin_attempts = 0, boarding_pin_locked_until = NULL WHERE id = $1`,
			order.ID); err != nil {
			return fmt.Errorf("reset boarding pin attempts: %w", err)
		}
		_, _ = tx.ExecContext(ctx,
			`INSERT INTO ride_boarding_pin_events (order_id, courier_id, event, attempts) VALUES ($1, NULLIF($2, '')::uuid, 'pin_verified', 0)`,
			order.ID, request.ActorID)
		return nil
	}

	// Wrong PIN: apply the pure attempt policy, persist the new state, and
	// record the antifraud signal exactly on the lock transition.
	policy := domain.EvaluateBoardingPINAttempt(order.BoardingPINAttempts, nullableTimePtr(order.BoardingPINLockedUntil), time.Now().UTC(), rideBoardingPINMaxAttempts())
	if !policy.Allowed {
		if policy.ShouldLock && policy.LockedUntil != nil {
			if _, err := tx.ExecContext(ctx,
				`UPDATE orders SET boarding_pin_attempts = $2, boarding_pin_locked_until = $3 WHERE id = $1`,
				order.ID, policy.NewAttempts, *policy.LockedUntil); err != nil {
				return fmt.Errorf("lock boarding pin: %w", err)
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO ride_boarding_pin_events (order_id, courier_id, event, attempts) VALUES ($1, NULLIF($2, '')::uuid, 'pin_locked', $3)`,
				order.ID, request.ActorID, policy.NewAttempts); err != nil {
				return fmt.Errorf("record boarding pin lock signal: %w", err)
			}
			telemetry.Default().RecordBoardingPINLocked()
			return domain.ErrBoardingPINLocked
		}
		telemetry.Default().RecordBoardingPINInvalid()
		return domain.ErrBoardingPINInvalid
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE orders SET boarding_pin_attempts = $2 WHERE id = $1`,
		order.ID, policy.NewAttempts); err != nil {
		return fmt.Errorf("record boarding pin attempt: %w", err)
	}
	telemetry.Default().RecordBoardingPINInvalid()
	return domain.ErrBoardingPINInvalid
}

// rideBoardingPINMaxAttempts reads the configured attempt limit with the
// conservative UNVERIFIED default (keputusan 2.15: 3 percobaan).
func rideBoardingPINMaxAttempts() int {
	if raw := strings.TrimSpace(os.Getenv("RIDE_BOARDING_PIN_MAX_ATTEMPTS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return domain.DefaultBoardingPINMaxAttempts
}

func nullableTimePtr(nt sql.NullTime) *time.Time {
	if !nt.Valid {
		return nil
	}
	t := nt.Time
	return &t
}

// isBoardingPINGateError reports whether the error is a boarding-PIN gate
// outcome (as opposed to an infrastructure failure): gate outcomes leave the
// order status untouched, so the transaction carrying attempt counters may be
// committed before the error propagates.
func isBoardingPINGateError(err error) bool {
	return err != nil && (err.Error() == domain.ErrBoardingPINRequired.Error() ||
		err.Error() == domain.ErrBoardingPINInvalid.Error() ||
		err.Error() == domain.ErrBoardingPINLocked.Error())
}
