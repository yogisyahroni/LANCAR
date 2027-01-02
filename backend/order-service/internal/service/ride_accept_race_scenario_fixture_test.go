package service_test

// DDL minimal namun setia pada guard produksi untuk skenario balapan accept
// ride: row lock, trigger state_version, dan indeks idempotensi transisi.
func rideRaceDDL() []string {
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
			order_number varchar(64) NOT NULL DEFAULT 'WP30-RIDE',
			customer_id uuid NOT NULL,
			model varchar(64) NOT NULL DEFAULT 'ride',
			status varchar(32) NOT NULL DEFAULT 'searching',
			service_category varchar(64) NOT NULL DEFAULT 'ride_hailing',
			service_sub_type varchar(64),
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
			batch_id uuid,
			boarding_pin_hash varchar(255),
			boarding_pin_attempts int NOT NULL DEFAULT 0,
			boarding_pin_locked_until timestamptz,
			dispatch_expiry timestamp,
			food_eta_actual_ready_at timestamptz,
			picked_up_at timestamptz,
			delivered_at timestamptz,
			driver_arrived_at timestamptz,
			waiting_contract_started_at timestamptz,
			waiting_contract_ends_at timestamptz,
			on_trip_at timestamptz,
			assigned_at timestamptz,
			waiting_block_minutes int NOT NULL DEFAULT 0,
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
	}
}
