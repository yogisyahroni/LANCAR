package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"tembus/auth-service/internal/domain"
	"tembus/auth-service/internal/observability"
	"time"
)

func (s *AuthService) VerifyCourierLiveness(ctx context.Context, userID string, imageBase64 string) (bool, error) {
	profile, err := s.courierRepo.GetProfileByUserID(ctx, userID)
	if err != nil {
		return false, errors.New("courier profile not found")
	}

	success, err := s.livenessService.Verify(ctx, imageBase64)
	if err != nil {
		return false, fmt.Errorf("liveness check failed: %w", err)
	}

	if success {
		err = s.courierRepo.UpdateLivenessStatus(ctx, profile.ID, true)
		if err != nil {
			return false, err
		}

		// Create Audit Log
		s.writeAuditLog(ctx, &domain.AuditLog{
			ActorID:  userID,
			Action:   "liveness_verification_success",
			TargetID: profile.ID,
			Payload:  "{}",
		})
	}

	return success, nil
}

// maxIdentityVerificationAttempts is how many provider calls a courier gets
// before the next request goes to manual admin review without another vendor
// call. Conservative default, pending owner/legal sign-off (RH-010 evidence).
const maxIdentityVerificationAttempts = 3

// SetIdentityVerification wires face match and the NIK hash pepper used for
// cross-account deduplication. Separate from NewAuthService so existing call
// sites and tests keep compiling.
func (s *AuthService) SetIdentityVerification(face FaceMatchService, pepper string) {
	s.faceMatchService = face
	s.nikHashPepper = pepper
}

// VerifyCourierKTP runs provider KTP verification, matches the registration
// selfie against the KTP portrait, and rejects a NIK already used by another
// courier account. The raw NIK never leaves this function: only an HMAC-SHA256
// hash is persisted, and no image copy is stored.
func (s *AuthService) VerifyCourierKTP(ctx context.Context, userID string, imageBase64 string, selfieBase64 string) (*KTPVerificationResult, error) {
	profile, err := s.courierRepo.GetProfileByUserID(ctx, userID)
	if err != nil {
		return nil, errors.New("courier profile not found")
	}

	// A cached success answers retries (dropped response, client retry) without
	// spending another vendor call.
	if profile.IdentityVerifiedAt != nil {
		cached := &KTPVerificationResult{Verified: true, Provider: "cached", Reason: "already_verified"}
		var payload struct {
			Provider string `json:"provider"`
		}
		if json.Unmarshal(profile.IdentityVerificationCache, &payload) == nil && payload.Provider != "" {
			cached.Provider = payload.Provider
		}
		observability.RecordCourierKYC("verified", "cached")
		return cached, nil
	}

	docs, err := s.courierRepo.GetDocuments(ctx, profile.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to load courier documents: %w", err)
	}

	var ktpDoc *domain.CourierDocument
	for _, doc := range docs {
		if doc.DocumentType == "ktp" {
			ktpDoc = doc
			break
		}
	}
	if ktpDoc == nil {
		observability.RecordCourierKYC("request_error", "ktp_document_missing")
		return nil, ErrKTPDocumentMissing
	}

	// Attempt budget is checked before the provider call so the request after
	// the budget is spent lands in the manual review queue for free.
	if profile.IdentityReviewRequired || profile.IdentityVerificationAttempts >= maxIdentityVerificationAttempts {
		if !profile.IdentityReviewRequired {
			// Ini SATU-SATUNYA yang menggagalkan alur, karena posisinya berbeda:
			// anggaran percobaan verifikasi sudah habis, dan flag review adalah
			// satu-satunya jalan agar akun ini masuk antrean pemeriksaan manual.
			// Bila penandaannya gagal tetapi alur dilanjutkan, pengguna bisa
			// mencoba lagi berkali-kali tanpa pernah masuk antrean — persis yang
			// dicegah oleh batas percobaan itu.
			if markErr := s.courierRepo.MarkIdentityReviewRequired(ctx, profile.ID); markErr != nil {
				slog.ErrorContext(ctx, "identity review flag NOT persisted — user would escape the manual review queue",
					"profile_id", profile.ID, "user_id", userID, "error", markErr)
				return nil, fmt.Errorf("gagal menandai verifikasi untuk pemeriksaan manual: %w", markErr)
			}
		}
		s.auditIdentity(ctx, userID, profile.ID, ktpDoc.ID, "ktp_verification_review_required", "manual_review", "review_required")
		observability.RecordCourierKYC("review_required", "manual_review")
		return &KTPVerificationResult{Verified: false, Provider: "manual_review", Reason: "review_required", ReviewRequired: true}, nil
	}

	// Face match needs both images. Refuse before spending a vendor call when
	// the selfie is missing.
	if s.faceMatchService != nil && strings.TrimSpace(selfieBase64) == "" {
		observability.RecordCourierKYC("rejected", "selfie_required")
		return &KTPVerificationResult{Verified: false, Provider: "local", Reason: "selfie_required"}, nil
	}

	if _, err := s.courierRepo.IncrementIdentityAttempts(ctx, profile.ID); err != nil {
		return nil, fmt.Errorf("failed to record identity attempt: %w", err)
	}

	result, err := s.ktpService.VerifyKTP(ctx, imageBase64)
	if err != nil {
		observability.RecordCourierKYC("provider_error", "ktp_verify")
		return nil, fmt.Errorf("ktp verification failed: %w", err)
	}

	var faceScore float64
	if result.Verified && s.faceMatchService != nil {
		face, faceErr := s.faceMatchService.Match(ctx, imageBase64, selfieBase64)
		if faceErr != nil {
			observability.RecordCourierKYC("provider_error", "face_match")
			return nil, fmt.Errorf("face match failed: %w", faceErr)
		}
		faceScore = face.Score
		faceStatus := "rejected"
		if face.Matched {
			faceStatus = "verified"
		}
		metadata, _ := json.Marshal(map[string]any{
			"ktp_provider":  result.Provider,
			"face_provider": face.Provider,
		})
		if err := s.courierRepo.SaveFaceVerification(ctx, userID, faceStatus, face.Provider, face.Score, face.Reason, metadata); err != nil {
			return nil, fmt.Errorf("failed to save face verification: %w", err)
		}
		if !face.Matched {
			result.Verified = false
			result.Reason = "face_mismatch"
		}
	}

	if !result.Verified {
		s.auditIdentity(ctx, userID, profile.ID, ktpDoc.ID, "ktp_verification_failed", result.Provider, result.Reason)
		observability.RecordCourierKYC("rejected", result.Reason)
		return result, nil
	}

	// Dedupe: one NIK, one courier account. Only the HMAC hash is compared.
	nikHash := ""
	if s.nikHashPepper != "" && result.NIK != "" {
		nikHash = hashNIK(result.NIK, s.nikHashPepper)
		existing, lookupErr := s.courierRepo.GetProfileByIdentityHash(ctx, nikHash)
		if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
			return nil, fmt.Errorf("failed to check identity hash: %w", lookupErr)
		}
		if existing != nil && existing.ID != profile.ID {
			s.auditIdentity(ctx, userID, profile.ID, ktpDoc.ID, "ktp_verification_duplicate_nik", result.Provider, "nik_already_registered")
			observability.RecordCourierKYC("rejected", "nik_already_registered")
			return nil, domain.ErrIdentityHashTaken
		}
	}

	if err := s.courierRepo.VerifyDocument(ctx, ktpDoc.ID, result.Provider); err != nil {
		return nil, err
	}

	cache, _ := json.Marshal(map[string]any{
		"provider":    result.Provider,
		"verified":    true,
		"face_score":  faceScore,
		"verified_at": time.Now().UTC(),
	})
	if err := s.courierRepo.SaveIdentityVerification(ctx, profile.ID, nikHash, cache); err != nil {
		return nil, err
	}

	s.auditIdentity(ctx, userID, profile.ID, ktpDoc.ID, "ktp_verification_success", result.Provider, result.Reason)
	observability.RecordCourierKYC("verified", "ktp_passed")
	return result, nil
}

// auditIdentity records the verdict without any identity data: no NIK, name,
// birth date, or image reference reaches the audit log.
func (s *AuthService) auditIdentity(ctx context.Context, userID, profileID, docID, action, provider, reason string) {
	s.writeAuditLog(ctx, &domain.AuditLog{
		ActorID:  userID,
		Action:   action,
		TargetID: profileID,
		Payload:  fmt.Sprintf(`{"provider": "%s", "document_id": "%s", "reason": "%s"}`, provider, docID, reason),
	})
}

// hashNIK derives the dedupe key. HMAC-SHA256 with a server pepper so the hash
// cannot be reversed by brute-forcing the 16-digit NIK space.
func hashNIK(nik, pepper string) string {
	mac := hmac.New(sha256.New, []byte(pepper))
	mac.Write([]byte(strings.TrimSpace(nik)))
	return hex.EncodeToString(mac.Sum(nil))
}
