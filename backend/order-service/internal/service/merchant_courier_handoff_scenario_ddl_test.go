package service_test

// DDL skenario serah terima merchant-kurir: tabel order, bukti scan, item food,
// settlement dengan trigger konteks finansial, dan ledger dengan idempotency
// key unik seperti produksi.
func handoffScenarioDDL() []string {
	return []string{
		`CREATE FUNCTION increment_order_state_version() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.status IS DISTINCT FROM OLD.status THEN
				NEW.state_version = GREATEST(COALESCE(OLD.state_version, 1) + 1, 1);
			END IF;
			NEW.updated_at = COALESCE(NEW.updated_at, NOW());
			RETURN NEW;
		END; $$`,
		`CREATE TABLE orders (
			id uuid PRIMARY KEY,
			order_number varchar(64) NOT NULL DEFAULT 'WP30-FOOD',
			customer_id uuid NOT NULL,
			merchant_id uuid,
			model varchar(64) NOT NULL DEFAULT 'food',
			status varchar(32) NOT NULL DEFAULT 'accepted',
			service_category varchar(64) NOT NULL DEFAULT 'food',
			service_sub_type varchar(64),
			service_code varchar(64),
			logistics_provider varchar(64),
			state_version bigint NOT NULL DEFAULT 1,
			currency_code varchar(3) NOT NULL DEFAULT 'IDR',
			currency_minor_unit smallint NOT NULL DEFAULT 0,
			base_price_minor bigint NOT NULL DEFAULT 0,
			volumetric_surcharge_minor bigint NOT NULL DEFAULT 0,
			dynamic_price_minor bigint NOT NULL DEFAULT 0,
			total_price_minor bigint NOT NULL DEFAULT 0,
			base_price_idr bigint NOT NULL DEFAULT 0,
			volumetric_surcharge_idr bigint NOT NULL DEFAULT 0,
			dynamic_price_idr bigint NOT NULL DEFAULT 0,
			total_price_idr bigint NOT NULL DEFAULT 0,
			platform_fee_idr bigint NOT NULL DEFAULT 0,
			pricing_snapshot jsonb NOT NULL DEFAULT '{}'::jsonb,
			settlement_snapshot jsonb NOT NULL DEFAULT '{}'::jsonb,
			pickup_lat double precision NOT NULL DEFAULT 0,
			pickup_lng double precision NOT NULL DEFAULT 0,
			dropoff_lat double precision NOT NULL DEFAULT 0,
			dropoff_lng double precision NOT NULL DEFAULT 0,
			batch_id uuid,
			boarding_pin_hash varchar(255),
			boarding_pin_attempts int NOT NULL DEFAULT 0,
			boarding_pin_locked_until timestamptz,
			dispatch_expiry timestamp,
			food_eta_actual_ready_at timestamptz,
			merchant_accepted_at timestamptz,
			food_ready_at timestamptz,
			picked_up_at timestamptz,
			delivered_at timestamptz,
			driver_arrived_at timestamptz,
			waiting_contract_started_at timestamptz,
			waiting_contract_ends_at timestamptz,
			on_trip_at timestamptz,
			assigned_at timestamptz,
			waiting_block_minutes int NOT NULL DEFAULT 0,
			cancellation_reason text,
			cancelled_at timestamptz,
			reject_reason text,
			updated_at timestamptz NOT NULL DEFAULT NOW()
		)`,
		`CREATE TRIGGER orders_state_version_trigger BEFORE UPDATE OF status ON orders
			FOR EACH ROW EXECUTE FUNCTION increment_order_state_version()`,
		`CREATE TABLE order_legs (
			id uuid PRIMARY KEY,
			order_id uuid NOT NULL REFERENCES orders(id),
			leg_number smallint NOT NULL DEFAULT 1,
			courier_id uuid,
			status varchar(32) NOT NULL DEFAULT 'pending',
			assigned_at timestamptz,
			updated_at timestamptz NOT NULL DEFAULT NOW(),
			UNIQUE (order_id, leg_number)
		)`,
		`CREATE TABLE order_events (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			order_id uuid NOT NULL,
			user_id uuid NOT NULL,
			event_type varchar(64) NOT NULL,
			description text,
			created_at timestamptz NOT NULL DEFAULT NOW(),
			metadata jsonb,
			version bigint NOT NULL DEFAULT 0,
			actor_id varchar(64),
			actor_role varchar(32),
			from_status varchar(32),
			to_status varchar(32),
			reason text,
			idempotency_key varchar(160)
		)`,
		`CREATE UNIQUE INDEX idx_order_events_transition_idempotency
			ON order_events(idempotency_key) WHERE idempotency_key IS NOT NULL`,
		`CREATE UNIQUE INDEX idx_order_events_order_version
			ON order_events(order_id, version) WHERE version > 0`,
		`CREATE TABLE package_scans (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			order_id uuid NOT NULL,
			scan_type varchar(32) NOT NULL,
			scanned_by uuid NOT NULL,
			scanned_by_role varchar(32),
			latitude double precision,
			longitude double precision,
			photo_url text,
			bag_number varchar(64),
			idempotency_key varchar(160),
			scanned_at timestamptz NOT NULL DEFAULT NOW(),
			created_at timestamptz NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE food_order_items (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			order_id uuid NOT NULL,
			menu_item_id uuid NOT NULL,
			item_name varchar(255),
			item_price bigint NOT NULL,
			quantity int NOT NULL,
			notes text,
			subtotal bigint NOT NULL,
			created_at timestamptz NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE payment_links (
			id uuid PRIMARY KEY,
			order_id uuid NOT NULL,
			merchant_id uuid NOT NULL,
			item_price bigint NOT NULL DEFAULT 0,
			merchant_fee_amount bigint NOT NULL DEFAULT 0,
			delivery_fee_amount bigint NOT NULL DEFAULT 0,
			status varchar(32) NOT NULL DEFAULT 'PAID'
		)`,
		`CREATE FUNCTION scenario_settlement_context() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			NEW.market_code := 'ID';
			NEW.currency_code := 'IDR';
			NEW.currency_minor_unit := 0;
			NEW.gross_item_price_minor := NEW.gross_item_price_idr;
			NEW.merchant_fee_minor := NEW.merchant_fee_idr;
			NEW.disbursement_fee_minor := NEW.disbursement_fee_idr;
			NEW.merchant_promo_discount_minor := NEW.merchant_promo_discount_idr;
			NEW.net_payout_minor := NEW.net_payout_idr;
			RETURN NEW;
		END; $$`,
		`CREATE TABLE merchant_settlements (
			id uuid PRIMARY KEY,
			payment_link_id uuid REFERENCES payment_links(id) ON DELETE SET NULL,
			merchant_id uuid NOT NULL,
			order_id uuid NOT NULL,
			gross_item_price_idr bigint NOT NULL CHECK (gross_item_price_idr > 0),
			merchant_fee_idr bigint NOT NULL DEFAULT 0 CHECK (merchant_fee_idr >= 0),
			disbursement_fee_idr bigint NOT NULL DEFAULT 0,
			merchant_promo_discount_idr bigint NOT NULL DEFAULT 0,
			net_payout_idr bigint NOT NULL CHECK (net_payout_idr >= 0),
			market_code varchar(16) NOT NULL,
			currency_code varchar(3) NOT NULL,
			currency_minor_unit smallint NOT NULL,
			gross_item_price_minor bigint NOT NULL,
			merchant_fee_minor bigint NOT NULL,
			disbursement_fee_minor bigint NOT NULL,
			merchant_promo_discount_minor bigint NOT NULL,
			net_payout_minor bigint NOT NULL,
			status varchar(32) NOT NULL DEFAULT 'HOLDING'
				CHECK (status IN ('HOLDING','PROCESSING','COMPLETED','FAILED','DISPUTED')),
			idempotency_key varchar(160) NOT NULL UNIQUE,
			pod_confirmed_at timestamptz,
			holding_release_at timestamptz,
			settled_at timestamptz,
			disbursement_ref varchar(255),
			failure_reason text,
			retry_count int NOT NULL DEFAULT 0,
			metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
			created_by_admin_id uuid,
			created_at timestamptz NOT NULL DEFAULT NOW(),
			updated_at timestamptz NOT NULL DEFAULT NOW(),
			CHECK (currency_code <> 'IDR' OR (
				gross_item_price_minor = gross_item_price_idr AND
				merchant_fee_minor = merchant_fee_idr AND
				disbursement_fee_minor = disbursement_fee_idr AND
				merchant_promo_discount_minor = merchant_promo_discount_idr AND
				net_payout_minor = net_payout_idr))
		)`,
		`CREATE TRIGGER merchant_settlements_context_trigger BEFORE INSERT ON merchant_settlements
			FOR EACH ROW EXECUTE FUNCTION scenario_settlement_context()`,
		`CREATE TABLE ledger_journals (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			journal_type varchar(64) NOT NULL,
			reference_type varchar(64) NOT NULL,
			reference_id varchar(160) NOT NULL,
			idempotency_key varchar(160) NOT NULL UNIQUE,
			reason text,
			metadata jsonb,
			created_by varchar(64),
			actor_role varchar(32),
			currency_code varchar(3) NOT NULL DEFAULT 'IDR',
			currency_minor_unit smallint NOT NULL DEFAULT 0,
			created_at timestamptz NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE ledger_entries (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			journal_id uuid NOT NULL REFERENCES ledger_journals(id),
			account_name varchar(160) NOT NULL,
			currency_code varchar(3) NOT NULL DEFAULT 'IDR',
			currency_minor_unit smallint NOT NULL DEFAULT 0,
			debit_minor bigint NOT NULL DEFAULT 0,
			credit_minor bigint NOT NULL DEFAULT 0,
			debit_idr bigint NOT NULL DEFAULT 0,
			credit_idr bigint NOT NULL DEFAULT 0,
			created_at timestamptz NOT NULL DEFAULT NOW()
		)`,
	}
}
