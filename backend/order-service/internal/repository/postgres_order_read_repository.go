package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"tembus/order-service/internal/domain"
)

func (r *postgresRepo) GetByID(ctx context.Context, id string) (*domain.Order, error) {
	query := `SELECT 
				o.id, o.order_number, o.customer_id, o.model, o.status, 
				ST_Y(o.pickup_location::geometry), ST_X(o.pickup_location::geometry), o.pickup_address, COALESCE(o.pickup_city, ''), COALESCE(o.pickup_zip_code, ''),
				ST_Y(o.dropoff_location::geometry), ST_X(o.dropoff_location::geometry), o.dropoff_address, COALESCE(o.dropoff_city, ''), COALESCE(o.dropoff_zip_code, ''),
				COALESCE(o.length, 0), COALESCE(o.width, 0), COALESCE(o.height, 0), COALESCE(o.weight, 0), COALESCE(o.item_description, ''), COALESCE(o.item_image_url, ''),
				COALESCE(o.distance_km, 0), COALESCE(o.included_distance_km, 0), COALESCE(o.distance_fee_idr, 0), COALESCE(o.volumetric_weight_kg, 0),
				COALESCE(o.base_price_idr, 0), COALESCE(o.volumetric_surcharge_idr, 0),
				COALESCE(o.dynamic_price_idr, 0), COALESCE(o.surge_fee_idr, 0), COALESCE(o.discount_idr, 0), COALESCE(o.promo_code, ''), COALESCE(o.promo_sponsor, 'platform'),
				COALESCE(o.surge_multiplier, 1), COALESCE(o.weather_multiplier, 1), COALESCE(o.traffic_multiplier, 1), COALESCE(o.pricing_snapshot::text, ''),
				COALESCE(o.total_price_idr, 0), COALESCE(o.handover_token, ''), o.dispatch_expiry, o.batch_id, o.sequence_no,
				COALESCE((SELECT ol.courier_id::text FROM order_legs ol WHERE ol.order_id = o.id AND ol.leg_number = 1 LIMIT 1), ''),
				COALESCE(o.awb_number, ''), COALESCE(o.tracking_url, ''),
				COALESCE(o.receiver_name, ''), COALESCE(o.receiver_phone, ''), COALESCE(o.routing_code, ''),
				COALESCE(o.tax_rule_code, ''), COALESCE(o.ppn_rate_effective_pct, 0), COALESCE(o.ppn_rate_statutory_pct, 0), COALESCE(o.dpp_idr, 0), COALESCE(o.ppn_idr, 0),
				COALESCE(o.tax_invoice_required, false), COALESCE(o.tax_invoice_status, ''), COALESCE(o.platform_fee_idr, 0), COALESCE(o.platform_fee_pct, 0), COALESCE(o.promo_subsidy_idr, 0),
								COALESCE(o.service_sub_type, ''), COALESCE(o.service_code, ''), COALESCE(o.merchant_id::text, ''), o.merchant_accepted_at, o.assigned_at, o.driver_arrived_at, o.prep_time_minutes, o.food_ready_at,
				o.food_eta_predicted_at, o.food_eta_actual_ready_at, o.picked_up_at, o.delivered_at,
				COALESCE(o.contactless, false),
				COALESCE(o.order_notes, ''),
				COALESCE(o.cutlery, 'default'), COALESCE(o.delivery_note, ''),
				COALESCE(o.gift_mode, false), COALESCE(o.receiver_privacy, 'standard'),
				COALESCE(o.group_order_id::text, ''),
				o.scheduled_at,
				COALESCE(o.service_category, ''), COALESCE(o.contract_version, '2026-09-01'), COALESCE(o.quote_id, ''),
				COALESCE(o.state_version, 1), COALESCE(o.correlation_id::text, ''), COALESCE(o.service_metadata, '{}'::jsonb),
				COALESCE(m.nama_toko, ''),
				o.created_at, o.updated_at,
				COALESCE(o.currency_code, 'IDR'), COALESCE(o.currency_minor_unit, 0),
				COALESCE(o.base_price_minor, 0), COALESCE(o.distance_fee_minor, 0),
				COALESCE(o.volumetric_surcharge_minor, 0), COALESCE(o.dynamic_price_minor, 0),
				COALESCE(o.discount_minor, 0), COALESCE(o.insurance_premium_minor, 0),
				COALESCE(o.platform_fee_minor, 0), COALESCE(o.promo_subsidy_minor, 0),
				COALESCE(o.total_price_minor, 0), COALESCE(o.dpp_minor, 0), COALESCE(o.ppn_minor, 0),
				COALESCE(o.tax_rule_version, ''), COALESCE(o.tax_jurisdiction, ''),
				COALESCE(o.boarding_pin_encrypted, NULL)
				FROM orders o
				LEFT JOIN merchants m ON m.id = o.merchant_id
				WHERE o.id = $1`

	o := &domain.Order{}
	var courierID, merchantID string
	var serviceMetadata []byte
	err := r.readDB.QueryRowContext(ctx, query, id).Scan(
		&o.ID, &o.OrderNumber, &o.CustomerID, &o.Model, &o.Status,
		&o.PickupLat, &o.PickupLng, &o.PickupAddress, &o.PickupCity, &o.PickupZipCode,
		&o.DropoffLat, &o.DropoffLng, &o.DropoffAddress, &o.DropoffCity, &o.DropoffZipCode,
		&o.Length, &o.Width, &o.Height, &o.Weight, &o.ItemDescription, &o.ItemImageURL,
		&o.DistanceKM, &o.IncludedDistanceKM, &o.DistanceFeeIDR, &o.VolumetricWeightKG,
		&o.BasePriceIDR, &o.VolumetricSurchargeIDR,
		&o.DynamicPriceIDR, &o.SurgeFeeIDR, &o.DiscountIDR, &o.PromoCode, &o.PromoSponsor,
		&o.SurgeMultiplier, &o.WeatherMultiplier, &o.TrafficMultiplier, &o.PricingSnapshot,
		&o.TotalPriceIDR, &o.HandoverToken, &o.DispatchExpiry, &o.BatchID, &o.SequenceNo, &courierID, &o.AWB, &o.TrackingURL,
		&o.ReceiverName, &o.ReceiverPhone, &o.RoutingCode,
		&o.TaxRuleCode, &o.PPNRateEffectivePct, &o.PPNRateStatutoryPct, &o.DPPIDR, &o.PPNIDR,
		&o.TaxInvoiceRequired, &o.TaxInvoiceStatus, &o.PlatformFeeIDR, &o.PlatformFeePct, &o.PromoSubsidyIDR,
		&o.ServiceSubType, &o.ServiceCode, &merchantID, &o.MerchantAcceptedAt, &o.AssignedAt, &o.DriverArrivedAt, &o.PrepTimeMinutes, &o.FoodReadyAt,
		&o.FoodETAPredictedAt, &o.FoodETAActualReadyAt, &o.PickedUpAt, &o.DeliveredAt,
		&o.Contactless,
		&o.OrderNotes,
		&o.Cutlery, &o.DeliveryNote, &o.GiftMode, &o.ReceiverPrivacy, &o.GroupOrderID,
		&o.ScheduledAt, // FB-123: NULL = pesan langsung
		&o.ServiceCategory, &o.ContractVersion, &o.QuoteID, &o.StateVersion, &o.CorrelationID, &serviceMetadata,
		&o.MerchantName,
		&o.CreatedAt, &o.UpdatedAt,
		&o.Currency, &o.CurrencyMinorUnit, &o.BasePriceMinor, &o.DistanceFeeMinor,
		&o.VolumetricSurchargeMinor, &o.DynamicPriceMinor, &o.DiscountMinor, &o.InsurancePremiumMinor,
		&o.PlatformFeeMinor, &o.PromoSubsidyMinor, &o.TotalPriceMinor, &o.DPPMinor, &o.PPNMinor,
		&o.TaxRuleVersion, &o.TaxJurisdiction,
		&o.BoardingPINEncrypted,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if courierID != "" {
		o.CourierID = &courierID
	}
	if merchantID != "" {
		o.MerchantID = &merchantID
	}
	// FB-123: IsScheduled = turunan dari scheduled_at (computed).
	o.IsScheduled = o.ScheduledAt != nil
	_ = json.Unmarshal(serviceMetadata, &o.ServiceMetadata)
	o.ApplyCanonicalOrderContract()
	return o, nil
}

func (r *postgresRepo) GetByOrderNumber(ctx context.Context, orderNumber string) (*domain.Order, error) {
	query := `SELECT 
				id, order_number, customer_id, model, status, 
				ST_Y(pickup_location::geometry), ST_X(pickup_location::geometry), pickup_address, COALESCE(pickup_city, ''), COALESCE(pickup_zip_code, ''),
				ST_Y(dropoff_location::geometry), ST_X(dropoff_location::geometry), dropoff_address, COALESCE(dropoff_city, ''), COALESCE(dropoff_zip_code, ''),
				COALESCE(length, 0), COALESCE(width, 0), COALESCE(height, 0), COALESCE(weight, 0), COALESCE(item_description, ''), COALESCE(item_image_url, ''),
				COALESCE(distance_km, 0), COALESCE(base_price_idr, 0), COALESCE(volumetric_surcharge_idr, 0),
				COALESCE(dynamic_price_idr, 0), COALESCE(total_price_idr, 0), COALESCE(handover_token, ''), dispatch_expiry, COALESCE(batch_id::text, ''), COALESCE(sequence_no, 0),
				COALESCE((SELECT ol.courier_id::text FROM order_legs ol WHERE ol.order_id = orders.id AND ol.leg_number = 1 LIMIT 1), ''),
				COALESCE(awb_number, ''), COALESCE(tracking_url, ''),
				COALESCE(receiver_name, ''), COALESCE(receiver_phone, ''), COALESCE(routing_code, ''),
				COALESCE(tax_rule_code, ''), COALESCE(ppn_rate_effective_pct, 0), COALESCE(ppn_rate_statutory_pct, 0), COALESCE(dpp_idr, 0), COALESCE(ppn_idr, 0),
				COALESCE(tax_invoice_required, false), COALESCE(tax_invoice_status, ''), COALESCE(platform_fee_idr, 0), COALESCE(platform_fee_pct, 0), COALESCE(promo_subsidy_idr, 0),
				created_at, updated_at,
				COALESCE(currency_code, 'IDR'), COALESCE(currency_minor_unit, 0),
				COALESCE(base_price_minor, 0), COALESCE(distance_fee_minor, 0),
				COALESCE(volumetric_surcharge_minor, 0), COALESCE(dynamic_price_minor, 0),
				COALESCE(discount_minor, 0), COALESCE(insurance_premium_minor, 0),
				COALESCE(platform_fee_minor, 0), COALESCE(promo_subsidy_minor, 0),
				COALESCE(total_price_minor, 0), COALESCE(dpp_minor, 0), COALESCE(ppn_minor, 0),
				COALESCE(tax_rule_version, ''), COALESCE(tax_jurisdiction, '')
			  FROM orders WHERE order_number = $1`

	o := &domain.Order{}
	var courierID string
	err := r.readDB.QueryRowContext(ctx, query, orderNumber).Scan(
		&o.ID, &o.OrderNumber, &o.CustomerID, &o.Model, &o.Status,
		&o.PickupLat, &o.PickupLng, &o.PickupAddress, &o.PickupCity, &o.PickupZipCode,
		&o.DropoffLat, &o.DropoffLng, &o.DropoffAddress, &o.DropoffCity, &o.DropoffZipCode,
		&o.Length, &o.Width, &o.Height, &o.Weight, &o.ItemDescription, &o.ItemImageURL,
		&o.DistanceKM, &o.BasePriceIDR, &o.VolumetricSurchargeIDR,
		&o.DynamicPriceIDR, &o.TotalPriceIDR, &o.HandoverToken, &o.DispatchExpiry, &o.BatchID, &o.SequenceNo, &courierID, &o.AWB, &o.TrackingURL,
		&o.ReceiverName, &o.ReceiverPhone, &o.RoutingCode,
		&o.TaxRuleCode, &o.PPNRateEffectivePct, &o.PPNRateStatutoryPct, &o.DPPIDR, &o.PPNIDR,
		&o.TaxInvoiceRequired, &o.TaxInvoiceStatus, &o.PlatformFeeIDR, &o.PlatformFeePct, &o.PromoSubsidyIDR,
		&o.CreatedAt, &o.UpdatedAt,
		&o.Currency, &o.CurrencyMinorUnit, &o.BasePriceMinor, &o.DistanceFeeMinor,
		&o.VolumetricSurchargeMinor, &o.DynamicPriceMinor, &o.DiscountMinor, &o.InsurancePremiumMinor,
		&o.PlatformFeeMinor, &o.PromoSubsidyMinor, &o.TotalPriceMinor, &o.DPPMinor, &o.PPNMinor,
		&o.TaxRuleVersion, &o.TaxJurisdiction,
		&o.BoardingPINEncrypted,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if courierID != "" {
		o.CourierID = &courierID
	}
	o.ApplyCanonicalOrderContract()
	return o, nil
}

func (r *postgresRepo) GetByAWB(ctx context.Context, awb string) (*domain.Order, error) {
	query := `SELECT 
				id, order_number, customer_id, model, status, 
				ST_Y(pickup_location::geometry), ST_X(pickup_location::geometry), pickup_address, COALESCE(pickup_city, ''), COALESCE(pickup_zip_code, ''),
				ST_Y(dropoff_location::geometry), ST_X(dropoff_location::geometry), dropoff_address, COALESCE(dropoff_city, ''), COALESCE(dropoff_zip_code, ''),
				COALESCE(length, 0), COALESCE(width, 0), COALESCE(height, 0), COALESCE(weight, 0), COALESCE(item_description, ''), COALESCE(item_image_url, ''),
				distance_km, base_price_idr, volumetric_surcharge_idr, 
				dynamic_price_idr, total_price_idr, COALESCE(handover_token, ''), dispatch_expiry, COALESCE(batch_id::text, ''), COALESCE(sequence_no, 0),
				COALESCE((SELECT ol.courier_id::text FROM order_legs ol WHERE ol.order_id = orders.id AND ol.leg_number = 1 LIMIT 1), ''),
				COALESCE(awb_number, ''), COALESCE(tracking_url, ''), created_at, updated_at,
				COALESCE(currency_code, 'IDR'), COALESCE(currency_minor_unit, 0),
				COALESCE(base_price_minor, 0), COALESCE(distance_fee_minor, 0),
				COALESCE(volumetric_surcharge_minor, 0), COALESCE(dynamic_price_minor, 0),
				COALESCE(discount_minor, 0), COALESCE(insurance_premium_minor, 0),
				COALESCE(platform_fee_minor, 0), COALESCE(promo_subsidy_minor, 0),
				COALESCE(total_price_minor, 0), COALESCE(dpp_minor, 0), COALESCE(ppn_minor, 0),
				COALESCE(tax_rule_version, ''), COALESCE(tax_jurisdiction, ''),
				COALESCE(logistics_provider, ''), COALESCE(logistics_service_type, ''),
				COALESCE(receiver_name, ''), COALESCE(receiver_phone, ''), COALESCE(routing_code, '')
				FROM orders WHERE awb_number = $1`

	o := &domain.Order{}
	var courierID string
	err := r.readDB.QueryRowContext(ctx, query, awb).Scan(
		&o.ID, &o.OrderNumber, &o.CustomerID, &o.Model, &o.Status,
		&o.PickupLat, &o.PickupLng, &o.PickupAddress, &o.PickupCity, &o.PickupZipCode,
		&o.DropoffLat, &o.DropoffLng, &o.DropoffAddress, &o.DropoffCity, &o.DropoffZipCode,
		&o.Length, &o.Width, &o.Height, &o.Weight, &o.ItemDescription, &o.ItemImageURL,
		&o.DistanceKM, &o.BasePriceIDR, &o.VolumetricSurchargeIDR,
		&o.DynamicPriceIDR, &o.TotalPriceIDR, &o.HandoverToken, &o.DispatchExpiry, &o.BatchID, &o.SequenceNo, &courierID, &o.AWB, &o.TrackingURL, &o.CreatedAt, &o.UpdatedAt,
		&o.Currency, &o.CurrencyMinorUnit, &o.BasePriceMinor, &o.DistanceFeeMinor,
		&o.VolumetricSurchargeMinor, &o.DynamicPriceMinor, &o.DiscountMinor, &o.InsurancePremiumMinor,
		&o.PlatformFeeMinor, &o.PromoSubsidyMinor, &o.TotalPriceMinor, &o.DPPMinor, &o.PPNMinor,
		&o.TaxRuleVersion, &o.TaxJurisdiction, &o.LogisticsProvider, &o.LogisticsServiceType,
		&o.ReceiverName, &o.ReceiverPhone, &o.RoutingCode,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if courierID != "" {
		o.CourierID = &courierID
	}
	o.ApplyCanonicalOrderContract()
	return o, nil
}

func (r *postgresRepo) GetByBatchID(ctx context.Context, batchID string) ([]*domain.Order, error) {
	query := `
		SELECT
			id, order_number, customer_id, model, status,
			ST_Y(pickup_location::geometry), ST_X(pickup_location::geometry), pickup_address,
			ST_Y(dropoff_location::geometry), ST_X(dropoff_location::geometry), dropoff_address,
			COALESCE(length, 0), COALESCE(width, 0), COALESCE(height, 0), COALESCE(weight, 0), COALESCE(item_description, ''), COALESCE(item_image_url, ''),
			distance_km, base_price_idr, volumetric_surcharge_idr,
			dynamic_price_idr, total_price_idr, handover_token, dispatch_expiry, batch_id, sequence_no,
			COALESCE((SELECT ol.courier_id::text FROM order_legs ol WHERE ol.order_id = orders.id AND ol.leg_number = 1 LIMIT 1), ''),
			created_at, updated_at,
			currency_code, currency_minor_unit, base_price_minor, distance_fee_minor,
			volumetric_surcharge_minor, dynamic_price_minor, discount_minor, insurance_premium_minor,
			platform_fee_minor, promo_subsidy_minor, total_price_minor, dpp_minor, ppn_minor,
			tax_rule_version, tax_jurisdiction
		FROM orders
		WHERE batch_id = $1
		ORDER BY sequence_no ASC
	`
	rows, err := r.readDB.QueryContext(ctx, query, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := []*domain.Order{}
	for rows.Next() {
		o := &domain.Order{}
		var courierID string
		err := rows.Scan(
			&o.ID, &o.OrderNumber, &o.CustomerID, &o.Model, &o.Status,
			&o.PickupLat, &o.PickupLng, &o.PickupAddress,
			&o.DropoffLat, &o.DropoffLng, &o.DropoffAddress,
			&o.Length, &o.Width, &o.Height, &o.Weight, &o.ItemDescription, &o.ItemImageURL,
			&o.DistanceKM, &o.BasePriceIDR, &o.VolumetricSurchargeIDR,
			&o.DynamicPriceIDR, &o.TotalPriceIDR, &o.HandoverToken, &o.DispatchExpiry, &o.BatchID, &o.SequenceNo, &courierID, &o.CreatedAt, &o.UpdatedAt,
			&o.Currency, &o.CurrencyMinorUnit, &o.BasePriceMinor, &o.DistanceFeeMinor,
			&o.VolumetricSurchargeMinor, &o.DynamicPriceMinor, &o.DiscountMinor, &o.InsurancePremiumMinor,
			&o.PlatformFeeMinor, &o.PromoSubsidyMinor, &o.TotalPriceMinor, &o.DPPMinor, &o.PPNMinor,
			&o.TaxRuleVersion, &o.TaxJurisdiction,
		)
		if err != nil {
			return nil, err
		}
		if courierID != "" {
			o.CourierID = &courierID
		}
		o.ApplyCanonicalOrderContract()
		orders = append(orders, o)
	}
	return orders, nil
}

// ListRecentTripsByCourier returns the completed rides a courier worked since
// `since`, newest first. It is the read path RH-016 needs to judge a driver's
// recent pattern at offer time, before the offer snapshot is written and
// therefore before any subsidy is frozen.
//
// Only the ride category is considered: a courier's delivery legs say nothing
// about incentive farming. `HadPickupIncentive` comes from the finalized offer
// snapshot, so the rule sees what was actually paid rather than what was
// quoted. The lateral joins keep this a single round trip instead of one query
// per trip, which matters because this runs inside the dispatch hot path.
func (r *postgresRepo) ListRecentTripsByCourier(ctx context.Context, courierID string, since time.Time, limit int) ([]domain.CourierTripSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	const query = `
		SELECT o.id::text,
		       o.customer_id::text,
		       leg.courier_id::text,
		       COALESCE(NULLIF(o.route_distance_meters, 0),
		                ROUND(COALESCE(o.distance_km, 0) * 1000)::bigint, 0),
		       COALESCE(snap.incentive_from_promo_idr, 0) > 0,
		       COALESCE(o.boarding_pin_locked_until IS NOT NULL, FALSE),
		       EXISTS (
		         SELECT 1 FROM ride_safety_alerts rsa
		          WHERE rsa.order_id = o.id AND rsa.alert_kind = $6
		       ),
		       o.created_at
		  FROM orders o
		  JOIN LATERAL (
		        SELECT ol.courier_id
		          FROM order_legs ol
		         WHERE ol.order_id = o.id
		         ORDER BY ol.leg_number
		         LIMIT 1
		       ) leg ON TRUE
		  LEFT JOIN LATERAL (
		        SELECT dos.incentive_from_promo_idr
		          FROM driver_offer_snapshots dos
		         WHERE dos.order_id = o.id AND dos.status = 'finalized'
		         ORDER BY dos.offer_seq DESC
		         LIMIT 1
		       ) snap ON TRUE
		 WHERE leg.courier_id::text = $1
		   AND o.service_category = $2
		   AND o.status = $3
		   AND o.created_at >= $4
		 ORDER BY o.created_at DESC
		 LIMIT $5`

	rows, err := r.readDB.QueryContext(ctx, query,
		courierID, domain.CanonicalRideHailing, string(domain.StatusCompleted), since, limit,
		domain.RideSafetyAlertRouteDeviation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	trips := make([]domain.CourierTripSummary, 0, limit)
	for rows.Next() {
		var trip domain.CourierTripSummary
		if err := rows.Scan(
			&trip.OrderID, &trip.CustomerID, &trip.CourierID,
			&trip.DistanceMetres, &trip.HadPickupIncentive,
			&trip.BoardingPINLocked, &trip.RouteDeviationAlerted, &trip.OccurredAt,
		); err != nil {
			return nil, err
		}
		trips = append(trips, trip)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return trips, nil
}

func (r *postgresRepo) ListByUserID(ctx context.Context, userID string, filter map[string]interface{}) ([]*domain.Order, error) {
	query := `SELECT 
				id, order_number, customer_id, model, status, 
				ST_Y(pickup_location::geometry), ST_X(pickup_location::geometry), pickup_address, 
				ST_Y(dropoff_location::geometry), ST_X(dropoff_location::geometry), dropoff_address, 
				COALESCE(length, 0), COALESCE(width, 0), COALESCE(height, 0), COALESCE(weight, 0), COALESCE(item_description, ''), COALESCE(item_image_url, ''),
				COALESCE(distance_km, 0), COALESCE(base_price_idr, 0), COALESCE(volumetric_surcharge_idr, 0),
				COALESCE(dynamic_price_idr, 0), COALESCE(total_price_idr, 0), COALESCE(handover_token, ''), dispatch_expiry, COALESCE(batch_id::text, ''), COALESCE(sequence_no, 0),
				COALESCE((SELECT ol.courier_id::text FROM order_legs ol WHERE ol.order_id = orders.id AND ol.leg_number = 1 LIMIT 1), ''),
				created_at, updated_at,
				COALESCE(currency_code, 'IDR'), COALESCE(currency_minor_unit, 0), COALESCE(base_price_minor, 0), COALESCE(distance_fee_minor, 0),
				COALESCE(volumetric_surcharge_minor, 0), COALESCE(dynamic_price_minor, 0), COALESCE(discount_minor, 0), COALESCE(insurance_premium_minor, 0),
				COALESCE(platform_fee_minor, 0), COALESCE(promo_subsidy_minor, 0), COALESCE(total_price_minor, 0), COALESCE(dpp_minor, 0), COALESCE(ppn_minor, 0),
				COALESCE(tax_rule_version, ''), COALESCE(tax_jurisdiction, ''),
				COALESCE(service_category, ''), COALESCE(service_sub_type, '')
				FROM orders WHERE customer_id = $1 ORDER BY created_at DESC`

	rows, err := r.readDB.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := []*domain.Order{}
	for rows.Next() {
		o := &domain.Order{}
		var courierID string
		err := rows.Scan(
			&o.ID, &o.OrderNumber, &o.CustomerID, &o.Model, &o.Status,
			&o.PickupLat, &o.PickupLng, &o.PickupAddress,
			&o.DropoffLat, &o.DropoffLng, &o.DropoffAddress,
			&o.Length, &o.Width, &o.Height, &o.Weight, &o.ItemDescription, &o.ItemImageURL,
			&o.DistanceKM, &o.BasePriceIDR, &o.VolumetricSurchargeIDR,
			&o.DynamicPriceIDR, &o.TotalPriceIDR, &o.HandoverToken, &o.DispatchExpiry, &o.BatchID, &o.SequenceNo, &courierID, &o.CreatedAt, &o.UpdatedAt,
			&o.Currency, &o.CurrencyMinorUnit, &o.BasePriceMinor, &o.DistanceFeeMinor,
			&o.VolumetricSurchargeMinor, &o.DynamicPriceMinor, &o.DiscountMinor, &o.InsurancePremiumMinor,
			&o.PlatformFeeMinor, &o.PromoSubsidyMinor, &o.TotalPriceMinor, &o.DPPMinor, &o.PPNMinor,
			&o.TaxRuleVersion, &o.TaxJurisdiction,
			&o.ServiceCategory, &o.ServiceSubType,
		)
		if err != nil {
			return nil, err
		}
		if courierID != "" {
			o.CourierID = &courierID
		}
		o.ApplyCanonicalOrderContract()
		orders = append(orders, o)
	}
	return orders, nil
}
