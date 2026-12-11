package repository

import (
	"context"
	"database/sql"
	"time"

	"tembus/order-service/internal/domain"
)

// LEG-2026-001 decision 4.2: the reconciliation queries. The lifecycle
// triggers only judge writes that happen after they exist; these read-only
// checks sweep the rows the triggers can never see. Status sets are copied
// verbatim from migration 20261211000003 so the sweep and the enforcement can
// never disagree.
const legTerminalOrderStatuses = `(
	'delivered', 'cancelled', 'cancelled_by_customer', 'cancelled_by_driver',
	'cancelled_no_driver', 'no_courier_found', 'completed', 'rejected', 'failed'
)`

const legActiveWorkStatuses = `('assigned', 'picked_up', 'in_transit', 'delivering', 'handed_over')`

const legFindingsSampleLimit = 20

type LegReconciliationRepo struct {
	readDB *sql.DB
}

func NewLegReconciliationRepo(readDB *sql.DB) *LegReconciliationRepo {
	return &LegReconciliationRepo{readDB: readDB}
}

// Reconcile runs the three finding queries and returns the report. Every
// query is read-only against the replica; a slow sweep never blocks a write
// path.
func (r *LegReconciliationRepo) Reconcile(ctx context.Context) (domain.LegReconciliationReport, error) {
	report := domain.LegReconciliationReport{CheckedAt: time.Now().UTC()}

	// Rule 1 sweep: non-terminal orders without leg 1.
	if err := r.countAndSample(ctx, `
		SELECT o.id::text
		  FROM orders o
		 WHERE o.status NOT IN `+legTerminalOrderStatuses+`
		   AND NOT EXISTS (
		       SELECT 1 FROM order_legs ol
		        WHERE ol.order_id = o.id AND ol.leg_number = 1)`,
		&report.ActiveOrdersWithoutLeg); err != nil {
		return report, err
	}

	// CHECK-constraint sweep: active-work legs missing courier or assigned_at.
	if err := r.countAndSample(ctx, `
		SELECT ol.order_id::text
		  FROM order_legs ol
		 WHERE ol.status IN `+legActiveWorkStatuses+`
		   AND (ol.courier_id IS NULL OR ol.assigned_at IS NULL)`,
		&report.AssignedLegsWithoutCourier); err != nil {
		return report, err
	}

	// Status-drift sweep: the leg clearly lags its order. The leg stays
	// 'assigned' through the ride phases (accepted/driver_arrived/on_trip) by
	// design, so only pending/searching legs under a moved-on order, and
	// active-work legs under a terminal order, count as drift.
	if err := r.countAndSample(ctx, `
		SELECT o.id::text
		  FROM orders o
		  JOIN order_legs ol ON ol.order_id = o.id AND ol.leg_number = 1
		 WHERE (
		       (o.status IN ('accepted', 'driver_arrived', 'on_trip',
		                     'picked_up', 'in_transit', 'delivering', 'handed_over')
		        AND ol.status IN ('pending', 'searching'))
		    OR (o.status IN `+legTerminalOrderStatuses+`
		        AND ol.status IN `+legActiveWorkStatuses+`)
		   )`,
		&report.StatusDrift); err != nil {
		return report, err
	}

	return report, nil
}

// countAndSample fills the finding with the exact row count and up to
// legFindingsSampleLimit example IDs. The count runs as a wrapped subquery so
// it covers the full set; the sample scan stops early once the cap is reached.
func (r *LegReconciliationRepo) countAndSample(ctx context.Context, query string, finding *domain.LegReconciliationFinding) error {
	var count int
	if err := r.readDB.QueryRowContext(ctx, `SELECT count(*) FROM (`+query+`) t`).Scan(&count); err != nil {
		return err
	}
	finding.Count = count

	if count == 0 {
		return nil
	}

	rows, err := r.readDB.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()

	ids := make([]string, 0, legFindingsSampleLimit)
	for rows.Next() && len(ids) < legFindingsSampleLimit {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	finding.SampleIDs = ids
	return nil
}
