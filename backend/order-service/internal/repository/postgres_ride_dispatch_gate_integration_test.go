package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

// RH-010: ride dispatch may only offer couriers whose identity is fully
// verified (KTP, face, SIM, STNK, approved vehicle). Non-ride verticals keep
// their previous candidate set.
func TestFindCouriersByCapabilityRideRequiresFullIdentity(t *testing.T) {
	db := openRideTransitionTestDB(t)
	ctx := context.Background()

	const (
		lat = -8.9001
		lng = 116.1001
	)
	now := time.Now()

	insertCourier := func(t *testing.T, verifiedIdentity bool) string {
		t.Helper()
		userID := uuid.NewString()
		profileID := uuid.NewString()
		phone := "+6289" + uuid.NewString()[:10]
		if _, err := db.ExecContext(ctx,
			`INSERT INTO users (id, phone_number, full_name, role, status)
			 VALUES ($1, $2, $3, 'courier', 'active')`,
			userID, phone, "RH-010 gate "+phone); err != nil {
			t.Fatalf("insert user: %v", err)
		}

		var nikHash, identityVerifiedAt, faceVerifiedAt any
		if verifiedIdentity {
			nikHash = uuid.NewString()
			identityVerifiedAt = now
			faceVerifiedAt = now
		}

		if _, err := db.ExecContext(ctx, `
			INSERT INTO courier_profiles
			    (id, user_id, verification_status, onboarding_status, is_verified,
			     onboarding_checklist, is_online,
			     current_lat, current_lng, current_location, last_location_at,
			     service_categories, vehicle_type,
			     nik_hash, identity_verified_at, face_verified_at)
			VALUES ($1, $2, 'approved', 'ACTIVE', TRUE, '{"passed": true}'::jsonb, TRUE, $3, $4,
			        ST_SetSRID(ST_MakePoint($8, $9), 4326)::geography, NOW(),
			        ARRAY['can_ride'], 'matic', $5, $6, $7)`,
			profileID, userID, lat, lng, nikHash, identityVerifiedAt, faceVerifiedAt, lat, lng); err != nil {
			t.Fatalf("insert profile: %v", err)
		}

		documents := map[string]string{"ktp": "verified", "sim": "verified", "stnk": "verified"}
		if !verifiedIdentity {
			documents["sim"] = "pending_review"
		}
		for docType, status := range documents {
			var verifiedAt any
			if status == "verified" {
				verifiedAt = now
			}
			if _, err := db.ExecContext(ctx, `
				INSERT INTO courier_documents
				    (courier_id, doc_type, file_url, document_status, is_verified, verified_at)
				VALUES ($1, $2, $3, $4, $5, $6)`,
				profileID, docType, "https://example.test/"+docType, status,
				status == "verified", verifiedAt); err != nil {
				t.Fatalf("insert %s document: %v", docType, err)
			}
		}

		if _, err := db.ExecContext(ctx, `
			INSERT INTO courier_vehicles
			    (courier_profile_id, plate_number, vehicle_type, verification_status)
			VALUES ($1, $2, 'motor', 'approved')`,
			profileID, "B"+uuid.NewString()[:6]); err != nil {
			t.Fatalf("insert vehicle: %v", err)
		}
		return profileID
	}

	completeID := insertCourier(t, true)
	incompleteID := insertCourier(t, false)
	t.Cleanup(func() {
		cleanup := context.Background()
		for _, id := range []string{completeID, incompleteID} {
			_, _ = db.ExecContext(cleanup, `DELETE FROM courier_documents WHERE courier_id = $1`, id)
			_, _ = db.ExecContext(cleanup, `DELETE FROM courier_vehicles WHERE courier_profile_id = $1`, id)
			_, _ = db.ExecContext(cleanup, `DELETE FROM courier_profiles WHERE id = $1`, id)
		}
	})

	repo := NewAvailabilityRepository(db)
	offered := func() map[string]bool {
		t.Helper()
		couriers, err := repo.FindCouriersByCapability(ctx, "can_ride", 2, lat, lng)
		if err != nil {
			t.Fatalf("find ride couriers: %v", err)
		}
		found := make(map[string]bool, len(couriers))
		for _, courier := range couriers {
			found[courier.CourierID] = true
		}
		return found
	}

	first := offered()
	if !first[completeID] {
		t.Fatalf("fully verified courier %s missing from ride candidates: %v", completeID, first)
	}
	if first[incompleteID] {
		t.Fatalf("courier %s with unverified SIM must not be a ride candidate", incompleteID)
	}

	// Prove the identity gate is what excluded the second courier: once its
	// identity fields and SIM are verified it becomes a candidate.
	if _, err := db.ExecContext(ctx, `
		UPDATE courier_profiles
		SET nik_hash = $2, identity_verified_at = NOW(), face_verified_at = NOW()
		WHERE id = $1`, incompleteID, uuid.NewString()); err != nil {
		t.Fatalf("verify identity: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE courier_documents
		SET document_status = 'verified', is_verified = TRUE, verified_at = NOW()
		WHERE courier_id = $1 AND doc_type = 'sim'`, incompleteID); err != nil {
		t.Fatalf("verify SIM: %v", err)
	}

	second := offered()
	if !second[incompleteID] {
		t.Fatalf("courier %s should become a ride candidate after identity verification: %v", incompleteID, second)
	}
}
