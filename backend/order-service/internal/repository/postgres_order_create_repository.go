package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"tembus/order-service/internal/domain"
)

// Order Repository Implementation
//
// Create persists the order and its execution leg inside one transaction.
// The execution-leg lifecycle invariant (LEG-2026-001) is a DEFERRABLE
// constraint trigger judged at COMMIT, so the order and its leg must land
// together or the database rejects the whole create. Before the leg existed
// here, every new order was born legless and the courier assignment later
// had nowhere to land — the defect RH-017's live testing exposed.
func (r *postgresRepo) Create(ctx context.Context, o *domain.Order) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin order create: %w", err)
	}
	if err := r.insertOrder(ctx, tx, o); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := r.insertExecutionLeg(ctx, tx, o); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("create execution leg: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit order create: %w", err)
	}
	return nil
}

// insertExecutionLeg creates the order's single execution leg (LEG-2026-001,
// owner decision 3: leg writes only happen at the transition boundary). Every
// non-terminal order owns leg 1 from birth: the lifecycle trigger enforces its
// existence at commit, and the courier assignment later lands on this row.
// status 'pending' matches the schema default and courier_id stays NULL until
// the accepting transition stamps it; ON CONFLICT keeps a retried create from
// failing on its own row.
func (r *postgresRepo) insertExecutionLeg(ctx context.Context, q execer, o *domain.Order) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO order_legs (order_id, leg_number, status, assigned_fee_idr)
		VALUES ($1, 1, 'pending', 0)
		ON CONFLICT (order_id, leg_number) DO NOTHING`, o.ID)
	return err
}

// execer — interface minimal yang dipenuhi *sql.DB dan *sql.Tx,
// supaya insertOrder bisa dipakai baik langsung maupun dalam transaksi.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func sqlNullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func (r *postgresRepo) insertOrder(ctx context.Context, q execer, o *domain.Order) error {
	o.ApplyCanonicalOrderContract()
	serviceMetadata, _ := json.Marshal(o.ServiceMetadata)
	query := `INSERT INTO orders (
				id, order_number, customer_id, model, status, 
				pickup_location, pickup_address, pickup_city, pickup_zip_code,
				dropoff_location, dropoff_address, dropoff_city, dropoff_zip_code,
				length, width, height, weight, item_description, item_image_url,
				distance_km, included_distance_km, distance_fee_idr, volumetric_weight_kg,
				base_price_idr, volumetric_surcharge_idr, 
				dynamic_price_idr, surge_fee_idr, discount_idr, promo_code, promo_sponsor,
				surge_multiplier, weather_multiplier, traffic_multiplier, pricing_snapshot,
				total_price_idr, ppn_idr, mdr_idr, handover_token,
				dispatch_expiry, batch_id, sequence_no, receiver_name, receiver_phone, routing_code,
					tax_rule_code, ppn_rate_effective_pct, ppn_rate_statutory_pct, dpp_idr,
					tax_invoice_required, tax_invoice_status, platform_fee_idr, platform_fee_pct, promo_subsidy_idr,
						service_sub_type, merchant_id, prep_time_minutes,
					contactless,
					order_notes,
					-- FB-123: NULL = pesan langsung; diisi = terjadwal
					scheduled_at,
				service_category, contract_version, quote_id, state_version, correlation_id, service_metadata,
					-- F5: kontrak tunggu yang dibeli penumpang di muka. Disimpan saat
					-- order dibuat karena nominalnya sudah dibayar di muka; kalau
					-- ditulis belakangan, ada jendela waktu di mana penumpang sudah
					-- membayar tetapi order belum mencatat apa yang ia beli.
					waiting_block_minutes, waiting_prepaid_idr, waiting_policy_version,
					waiting_contract_started_at, waiting_contract_ends_at,
				created_at, updated_at
				) VALUES (
					$1, $2, $3, $4, $5, 
					ST_SetSRID(ST_MakePoint($6, $7), 4326), $8, $9, $10,
					ST_SetSRID(ST_MakePoint($11, $12), 4326), $13, $14, $15,
					$16, $17, $18, $19, $20, $21,
					$22, $23, $24, $25, $26, $27, $28, $29, $30, $31, $32, $33, $34, $35,
					$36, $37, $38, $39, $40, $41, $42, $43, $44,
					$45, $46, $47, $48, $49, $50, $51, $52, $53, $54, $55,
					$56, $57, $58, $59, $60,
					$61, $62, $63, $64, $65, $66, $67, $68, $69,
					$70, $71, $72, $73, $74
					)`

	// payment_mdr_fixed defaults to the shipped 2500 when no config repository
	// is wired; production always wires one, tests construct the repo without
	// it. A nil check keeps both honest instead of panicking in the test path.
	mdrFixed := 2500
	if r.configRepo != nil {
		mdrFixed = r.configRepo.GetIntConfig(ctx, "payment_mdr_fixed", 2500)
	}
	mdr := int64(mdrFixed)
	if o.PromoSponsor == "" {
		o.PromoSponsor = "platform"
	}
	if o.SurgeMultiplier == 0 {
		o.SurgeMultiplier = 1.0
	}
	if o.WeatherMultiplier == 0 {
		o.WeatherMultiplier = 1.0
	}
	if o.TrafficMultiplier == 0 {
		o.TrafficMultiplier = 1.0
	}

	_, err := q.ExecContext(ctx, query,
		o.ID, o.OrderNumber, o.CustomerID, o.Model, o.Status,
		o.PickupLng, o.PickupLat, o.PickupAddress, o.PickupCity, o.PickupZipCode,
		o.DropoffLng, o.DropoffLat, o.DropoffAddress, o.DropoffCity, o.DropoffZipCode,
		o.Length, o.Width, o.Height, o.Weight, o.ItemDescription, o.ItemImageURL,
		o.DistanceKM, o.IncludedDistanceKM, o.DistanceFeeIDR, o.VolumetricWeightKG,
		o.BasePriceIDR, o.VolumetricSurchargeIDR,
		o.DynamicPriceIDR, o.SurgeFeeIDR, o.DiscountIDR, o.PromoCode, o.PromoSponsor,
		// pricing_snapshot is jsonb: an empty string is invalid JSON, so orders
		// that carry no pricing snapshot (e.g. dine-in) must send NULL.
		o.SurgeMultiplier, o.WeatherMultiplier, o.TrafficMultiplier, sqlNullableString(o.PricingSnapshot),
		o.TotalPriceIDR, o.PPNIDR, mdr, o.HandoverToken,
		o.DispatchExpiry, o.BatchID, o.SequenceNo, o.ReceiverName, o.ReceiverPhone, o.RoutingCode,
		sqlNullableString(o.TaxRuleCode), o.PPNRateEffectivePct, o.PPNRateStatutoryPct, o.DPPIDR,
		o.TaxInvoiceRequired, o.TaxInvoiceStatus, o.PlatformFeeIDR, o.PlatformFeePct, o.PromoSubsidyIDR,
		o.ServiceSubType, o.MerchantID, o.PrepTimeMinutes,
		o.Contactless,
		o.OrderNotes,
		o.ScheduledAt, // FB-123
		sqlNullableString(string(o.ServiceCategory)), o.ContractVersion, sqlNullableString(o.QuoteID), o.StateVersion, sqlNullableString(o.CorrelationID), serviceMetadata,
		o.WaitingBlockMinutes, o.WaitingPrepaidIDR, o.WaitingPolicyVersion,
		o.WaitingContractStartedAt, o.WaitingContractEndsAt,
		o.CreatedAt, o.UpdatedAt,
	)
	if err != nil {
		return err
	}

	// RH-011: PIN naik — ride orders get a 4-digit boarding PIN at booking.
	// Only the HMAC hash is stored for the gate; the plaintext is returned to
	// the customer exactly once through the create response (o.BoardingPIN).
	// When RIDE_BOARDING_PIN_ENC_KEY is configured, an AES-256-GCM copy is also
	// stored so the customer can see the PIN again at driver_arrived after a
	// process death. Without the key nothing encrypted is written (fail-closed,
	// never worse than before).
	if o.ServiceCategory == domain.CanonicalRideHailing {
		pin, err := domain.GenerateBoardingPIN()
		if err != nil {
			return fmt.Errorf("generate boarding pin: %w", err)
		}
		hash, err := domain.HashBoardingPIN(pin)
		if err != nil {
			return fmt.Errorf("hash boarding pin: %w", err)
		}
		if _, err := q.ExecContext(ctx,
			`UPDATE orders SET boarding_pin_hash = $2 WHERE id = $1`, o.ID, hash); err != nil {
			return fmt.Errorf("persist boarding pin: %w", err)
		}
		if keyRaw := os.Getenv(domain.BoardingPINKeyEnv); keyRaw != "" {
			if key, keyErr := domain.LoadBoardingPINKey(keyRaw); keyErr == nil {
				if sealed, sealErr := domain.EncryptBoardingPIN(pin, key); sealErr == nil {
					if _, updErr := q.ExecContext(ctx,
						`UPDATE orders SET boarding_pin_encrypted = $2 WHERE id = $1`, o.ID, sealed); updErr != nil {
						return fmt.Errorf("persist encrypted boarding pin: %w", updErr)
					}
				}
			}
		}
		o.BoardingPIN = pin
	}
	if o.BranchID != nil && strings.TrimSpace(*o.BranchID) != "" {
		if _, err := q.ExecContext(ctx, `UPDATE orders SET branch_id = $1 WHERE id = $2`, *o.BranchID, o.ID); err != nil {
			return fmt.Errorf("persist order branch: %w", err)
		}
	}
	// FOOD-2026-016: keep checkout options in the same transaction as the
	// order insert. Separate UPDATE avoids changing the legacy positional
	// insert contract used by other order types.
	_, err = q.ExecContext(ctx, `
		UPDATE orders
		   SET cutlery = COALESCE(NULLIF($1, ''), 'default'),
		       delivery_note = NULLIF($2, ''),
		       gift_mode = $3,
		       receiver_privacy = COALESCE(NULLIF($4, ''), 'standard'),
		       group_order_id = NULLIF($5, '')::uuid,
		       currency_code = COALESCE(NULLIF($6, ''), 'IDR'),
		       currency_minor_unit = $7,
		       base_price_minor = $8,
		       distance_fee_minor = $9,
		       volumetric_surcharge_minor = $10,
		       dynamic_price_minor = $11,
		       discount_minor = $12,
		       insurance_premium_minor = $13,
		       platform_fee_minor = $14,
		       promo_subsidy_minor = $15,
		       total_price_minor = $16,
		       dpp_minor = $17,
		       ppn_minor = $18,
		       tax_rule_version = NULLIF($19, ''),
		       tax_jurisdiction = NULLIF($20, '')
		 WHERE id = $21`,
		o.Cutlery, o.DeliveryNote, o.GiftMode, o.ReceiverPrivacy, o.GroupOrderID,
		o.Currency, o.CurrencyMinorUnit, o.BasePriceMinor, o.DistanceFeeMinor,
		o.VolumetricSurchargeMinor, o.DynamicPriceMinor, o.DiscountMinor,
		o.InsurancePremiumMinor, o.PlatformFeeMinor, o.PromoSubsidyMinor,
		o.TotalPriceMinor, o.DPPMinor, o.PPNMinor, o.TaxRuleVersion,
		o.TaxJurisdiction, o.ID)
	return err
}
