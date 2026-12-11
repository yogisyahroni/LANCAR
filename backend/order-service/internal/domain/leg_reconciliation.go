package domain

import "time"

// LEG-2026-001 decision 4.2: the nightly reconciliation report. The invariants
// in migration 20261211000003 only judge NEW writes; rows written before the
// triggers existed stay dirty until something looks at them. This report is
// that something: three finding classes, each with a count and a bounded
// sample of offending IDs for the log/alert payload.
type LegReconciliationReport struct {
	// ActiveOrdersWithoutLeg: non-terminal orders (the terminal set is the
	// same vocabulary the lifecycle trigger refuses) that own no leg 1 row.
	ActiveOrdersWithoutLeg LegReconciliationFinding
	// AssignedLegsWithoutCourier: legs in an active-work status
	// (assigned, picked_up, in_transit, delivering, handed_over) missing
	// courier_id or assigned_at — the CHECK constraint rejects such rows on
	// new writes, so any here are legacy or hand-edited data.
	AssignedLegsWithoutCourier LegReconciliationFinding
	// StatusDrift: legs that clearly lag or contradict their order — leg
	// still pending/searching while the order moved past accepting, or the
	// leg still in an active-work status while the order is terminal.
	StatusDrift LegReconciliationFinding
	CheckedAt   time.Time
}

type LegReconciliationFinding struct {
	Count     int      `json:"count"`
	SampleIDs []string `json:"sample_ids,omitempty"`
}

// IsClean reports whether the database matches the invariants everywhere the
// triggers cannot see: zero findings of every class.
func (r LegReconciliationReport) IsClean() bool {
	return r.ActiveOrdersWithoutLeg.Count == 0 &&
		r.AssignedLegsWithoutCourier.Count == 0 &&
		r.StatusDrift.Count == 0
}
