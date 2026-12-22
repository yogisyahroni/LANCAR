package repository

import (
	"context"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

// Smoke repository ride bagian ketiga: abuse escalation dan appeal.
//
// Sebelum ini jalur ini hanya diuji dengan sqlmock
// (ride_abuse_appeal_repository_test.go) yang tidak pernah mengirim SQL ke
// Postgres. Dokumen: docs/bug-sweep/RIDE-REPO-SMOKE.md.
//
// Domain menolak eskalasi selain REFER_TO_REVIEW sebagai bahan banding, dan
// menolak alasan di bawah 10 karakter, jadi fixture memakai nilai yang sah -
// bukan menembus validasi dengan nilai apa pun.

func TestRideAbuseAppealRepositorySmoke(t *testing.T) {
	db := openRideSmokeDB(t)
	ctx := context.Background()
	f := seedRideSmoke(t, ctx, db)
	repo := NewRideAbuseAppealRepository(db)

	reason := "smoke test: penumpang membatalkan berulang dalam satu jam"

	// RecordRideAbuseEscalation - hanya REFER_TO_REVIEW yang dapat dibanding.
	escalationID, err := repo.RecordRideAbuseEscalation(ctx, domain.RideAbuseEscalation{
		SubjectID:     f.CustomerID,
		Action:        domain.RideAbuseReferToReview,
		CasesInWindow: 4,
		WindowDays:    30,
		Reason:        reason,
		RuleVersion:   "smoke-rule-v1",
		DecidedAt:     time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("RecordRideAbuseEscalation: %v", err)
	}
	if escalationID == "" {
		t.Fatal("RecordRideAbuseEscalation mengembalikan id kosong")
	}
	t.Cleanup(func() {
		// Urutan FK: appeal menunjuk escalation. Anak dulu, induk belakangan,
		// dan galatnya dilaporkan - sisa baris di sini membuat run kedua
		// menabrak uq_merchant_enforcement_appeals_open yang sama.
		if _, err := db.ExecContext(context.Background(),
			`DELETE FROM ride_abuse_appeals WHERE escalation_id = $1`, escalationID); err != nil {
			t.Errorf("cleanup ride_abuse_appeals: %v", err)
			return
		}
		if _, err := db.ExecContext(context.Background(),
			`DELETE FROM ride_abuse_escalations WHERE id = $1`, escalationID); err != nil {
			t.Errorf("cleanup ride_abuse_escalations: %v", err)
		}
	})

	// GetRideAbuseEscalation
	escalation, err := repo.GetRideAbuseEscalation(ctx, escalationID, f.CustomerID)
	if err != nil {
		t.Fatalf("GetRideAbuseEscalation: %v", err)
	}
	if escalation == nil || escalation.ID != escalationID {
		t.Fatalf("GetRideAbuseEscalation = %+v, want id %s", escalation, escalationID)
	}

	// CreateRideAbuseAppeal
	appeal, err := repo.CreateRideAbuseAppeal(ctx, domain.RideAbuseAppeal{
		EscalationID: escalationID,
		SubjectID:    f.CustomerID,
		Reason:       reason,
		// Domain mewajibkan appeal baru berstatus SUBMITTED; status kosong
		// ditolak sebelum menyentuh database.
		Status: domain.RideAbuseAppealSubmitted,
	})
	if err != nil {
		t.Fatalf("CreateRideAbuseAppeal: %v", err)
	}
	if appeal == nil || appeal.ID == "" {
		t.Fatal("CreateRideAbuseAppeal mengembalikan appeal tanpa id")
	}

	// GetRideAbuseAppeal
	got, err := repo.GetRideAbuseAppeal(ctx, appeal.ID)
	if err != nil {
		t.Fatalf("GetRideAbuseAppeal: %v", err)
	}
	if got == nil || got.ID != appeal.ID {
		t.Fatalf("GetRideAbuseAppeal = %+v, want id %s", got, appeal.ID)
	}

	// ListPendingRideAbuseAppeals - harus memuat appeal yang baru dibuat.
	pending, err := repo.ListPendingRideAbuseAppeals(ctx, 50)
	if err != nil {
		t.Fatalf("ListPendingRideAbuseAppeals: %v", err)
	}
	found := false
	for _, candidate := range pending {
		if candidate.ID == appeal.ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("appeal %s tidak muncul di daftar pending (%d baris)", appeal.ID, len(pending))
	}

	// DecideRideAbuseAppeal - salah satu status terminal yang sah.
	decided, err := repo.DecideRideAbuseAppeal(ctx, appeal.ID, got.Status, domain.RideAbuseAppealReview{
		Status:     domain.RideAbuseAppealUpheld,
		Note:       "smoke test: bukti pembatalan berulang terbukti sah",
		ReviewedBy: f.CustomerID,
	})
	if err != nil {
		t.Fatalf("DecideRideAbuseAppeal: %v", err)
	}
	if decided == nil || decided.Status != domain.RideAbuseAppealUpheld {
		t.Fatalf("DecideRideAbuseAppeal = %+v, want status %s", decided, domain.RideAbuseAppealUpheld)
	}
}
