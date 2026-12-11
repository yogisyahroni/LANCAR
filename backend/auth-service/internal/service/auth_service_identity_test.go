package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"tembus/auth-service/internal/domain"
)

// fakeIdentityCourierRepo embeds the interface so only the methods exercised by
// VerifyCourierKTP need real bodies.
type fakeIdentityCourierRepo struct {
	domain.CourierRepository

	profile     *domain.CourierProfile
	docs        []*domain.CourierDocument
	existing    *domain.CourierProfile
	lookupErr   error
	attempts    int
	docVerified bool
	savedID     bool
	faceSaved   bool
	reviewMark  bool
}

func (r *fakeIdentityCourierRepo) GetProfileByUserID(context.Context, string) (*domain.CourierProfile, error) {
	if r.profile == nil {
		return nil, sql.ErrNoRows
	}
	return r.profile, nil
}

func (r *fakeIdentityCourierRepo) GetDocuments(context.Context, string) ([]*domain.CourierDocument, error) {
	return r.docs, nil
}

func (r *fakeIdentityCourierRepo) IncrementIdentityAttempts(context.Context, string) (int, error) {
	r.attempts++
	return r.attempts, nil
}

func (r *fakeIdentityCourierRepo) GetProfileByIdentityHash(context.Context, string) (*domain.CourierProfile, error) {
	return r.existing, r.lookupErr
}

func (r *fakeIdentityCourierRepo) VerifyDocument(context.Context, string, string) error {
	r.docVerified = true
	return nil
}

func (r *fakeIdentityCourierRepo) SaveIdentityVerification(context.Context, string, string, []byte) error {
	r.savedID = true
	return nil
}

func (r *fakeIdentityCourierRepo) MarkIdentityReviewRequired(context.Context, string) error {
	r.reviewMark = true
	return nil
}

func (r *fakeIdentityCourierRepo) SaveFaceVerification(context.Context, string, string, string, float64, string, []byte) error {
	r.faceSaved = true
	return nil
}

type recordingAuditRepo struct {
	domain.AuditRepository
	logs []*domain.AuditLog
}

func (r *recordingAuditRepo) CreateAuditLog(_ context.Context, log *domain.AuditLog) error {
	r.logs = append(r.logs, log)
	return nil
}

type countingKTP struct {
	calls  int
	result *KTPVerificationResult
	err    error
}

func (k *countingKTP) VerifyKTP(context.Context, string) (*KTPVerificationResult, error) {
	k.calls++
	return k.result, k.err
}

type stubFaceMatch struct {
	calls  int
	result *FaceMatchResult
}

func (f *stubFaceMatch) Match(context.Context, string, string) (*FaceMatchResult, error) {
	f.calls++
	return f.result, nil
}

func newIdentityService(repo *fakeIdentityCourierRepo, ktp *countingKTP, face *stubFaceMatch, audit *recordingAuditRepo) *AuthService {
	svc := NewAuthService(nil, nil, nil, repo, audit, nil, nil, ktp, nil, nil)
	svc.SetIdentityVerification(face, "test-pepper")
	return svc
}

func identityProfile(attempts int, reviewRequired bool) *domain.CourierProfile {
	return &domain.CourierProfile{
		ID:                           "profile-1",
		UserID:                       "user-1",
		IdentityVerificationAttempts: attempts,
		IdentityReviewRequired:       reviewRequired,
		IdentityVerificationCache:    []byte(`{}`),
	}
}

func ktpDocument() *domain.CourierDocument {
	return &domain.CourierDocument{ID: "doc-ktp", DocumentType: "ktp"}
}

func TestVerifyCourierKTPRejectsMismatchedSelfie(t *testing.T) {
	repo := &fakeIdentityCourierRepo{
		profile: identityProfile(0, false),
		docs:    []*domain.CourierDocument{ktpDocument()},
	}
	ktp := &countingKTP{result: &KTPVerificationResult{Verified: true, Provider: "verihubs", NIK: "3173060510760011"}}
	face := &stubFaceMatch{result: &FaceMatchResult{Matched: false, Score: 0.2, Provider: "verihubs", Reason: "face_mismatch"}}
	audit := &recordingAuditRepo{}

	svc := newIdentityService(repo, ktp, face, audit)
	result, err := svc.VerifyCourierKTP(context.Background(), "user-1", "ktp-image", "selfie-image")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Verified {
		t.Fatal("expected the mismatched selfie to be rejected")
	}
	if result.Reason != "face_mismatch" {
		t.Fatalf("expected reason face_mismatch, got %q", result.Reason)
	}
	if !repo.faceSaved {
		t.Fatal("expected the face verdict to be stored")
	}
	if repo.docVerified || repo.savedID {
		t.Fatal("a rejected face match must not verify the KTP or identity")
	}
	if ktp.calls != 1 || face.calls != 1 {
		t.Fatalf("expected one vendor call each, got ktp=%d face=%d", ktp.calls, face.calls)
	}
}

func TestVerifyCourierKTPRejectsDuplicateNIK(t *testing.T) {
	repo := &fakeIdentityCourierRepo{
		profile:  identityProfile(0, false),
		docs:     []*domain.CourierDocument{ktpDocument()},
		existing: &domain.CourierProfile{ID: "profile-other"},
	}
	ktp := &countingKTP{result: &KTPVerificationResult{Verified: true, Provider: "verihubs", NIK: "3173060510760011"}}
	face := &stubFaceMatch{result: &FaceMatchResult{Matched: true, Score: 0.95, Provider: "verihubs"}}

	svc := newIdentityService(repo, ktp, face, &recordingAuditRepo{})
	_, err := svc.VerifyCourierKTP(context.Background(), "user-1", "ktp-image", "selfie-image")
	if !errors.Is(err, domain.ErrIdentityHashTaken) {
		t.Fatalf("expected ErrIdentityHashTaken, got %v", err)
	}
	if repo.docVerified || repo.savedID {
		t.Fatal("a duplicate NIK must not verify the KTP or identity")
	}
}

func TestVerifyCourierKTPFourthAttemptGoesToManualReview(t *testing.T) {
	repo := &fakeIdentityCourierRepo{
		profile: identityProfile(maxIdentityVerificationAttempts, false),
		docs:    []*domain.CourierDocument{ktpDocument()},
	}
	ktp := &countingKTP{result: &KTPVerificationResult{Verified: true, Provider: "verihubs"}}
	face := &stubFaceMatch{result: &FaceMatchResult{Matched: true, Score: 0.95}}

	svc := newIdentityService(repo, ktp, face, &recordingAuditRepo{})
	result, err := svc.VerifyCourierKTP(context.Background(), "user-1", "ktp-image", "selfie-image")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.ReviewRequired {
		t.Fatal("expected manual review after the attempt budget is spent")
	}
	if ktp.calls != 0 || face.calls != 0 {
		t.Fatalf("no vendor call is allowed on the review attempt, got ktp=%d face=%d", ktp.calls, face.calls)
	}
	if !repo.reviewMark {
		t.Fatal("expected the profile to be flagged for manual review")
	}
	if repo.attempts != 0 {
		t.Fatal("a review attempt must not consume the attempt budget")
	}
}

func TestVerifyCourierKTPNeverLeaksRawNIK(t *testing.T) {
	const nik = "3173060510760011"
	repo := &fakeIdentityCourierRepo{
		profile: identityProfile(0, false),
		docs:    []*domain.CourierDocument{ktpDocument()},
	}
	ktp := &countingKTP{result: &KTPVerificationResult{Verified: true, Provider: "verihubs", NIK: nik}}
	face := &stubFaceMatch{result: &FaceMatchResult{Matched: true, Score: 0.95, Provider: "verihubs"}}
	audit := &recordingAuditRepo{}

	svc := newIdentityService(repo, ktp, face, audit)
	result, err := svc.VerifyCourierKTP(context.Background(), "user-1", "ktp-image", "selfie-image")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Verified || !repo.savedID {
		t.Fatal("expected a verified identity to be persisted")
	}

	response, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	if strings.Contains(string(response), nik) {
		t.Fatal("the API response must not contain the raw NIK")
	}
	if len(audit.logs) == 0 {
		t.Fatal("expected an audit entry")
	}
	for _, entry := range audit.logs {
		if strings.Contains(entry.Payload, nik) {
			t.Fatalf("audit payload leaked the raw NIK: %s", entry.Payload)
		}
	}
}

func TestVerifyCourierKTPCachedSuccessSkipsVendor(t *testing.T) {
	verifiedAt := time.Now()
	profile := identityProfile(1, false)
	profile.IdentityVerifiedAt = &verifiedAt
	profile.IdentityVerificationCache = []byte(`{"provider":"verihubs"}`)

	repo := &fakeIdentityCourierRepo{profile: profile, docs: []*domain.CourierDocument{ktpDocument()}}
	ktp := &countingKTP{result: &KTPVerificationResult{Verified: true, Provider: "verihubs"}}
	face := &stubFaceMatch{result: &FaceMatchResult{Matched: true, Score: 0.95}}

	svc := newIdentityService(repo, ktp, face, &recordingAuditRepo{})
	result, err := svc.VerifyCourierKTP(context.Background(), "user-1", "ktp-image", "selfie-image")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Verified || result.Provider != "verihubs" {
		t.Fatalf("expected the cached provider verdict, got %+v", result)
	}
	if ktp.calls != 0 || face.calls != 0 {
		t.Fatalf("a cached success must not call the vendor, got ktp=%d face=%d", ktp.calls, face.calls)
	}
}

func TestVerifyCourierKTPRequiresSelfieBeforeVendorCall(t *testing.T) {
	repo := &fakeIdentityCourierRepo{
		profile: identityProfile(0, false),
		docs:    []*domain.CourierDocument{ktpDocument()},
	}
	ktp := &countingKTP{result: &KTPVerificationResult{Verified: true, Provider: "verihubs"}}
	face := &stubFaceMatch{result: &FaceMatchResult{Matched: true, Score: 0.95}}

	svc := newIdentityService(repo, ktp, face, &recordingAuditRepo{})
	result, err := svc.VerifyCourierKTP(context.Background(), "user-1", "ktp-image", "  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Verified || result.Reason != "selfie_required" {
		t.Fatalf("expected selfie_required, got %+v", result)
	}
	if ktp.calls != 0 {
		t.Fatal("a missing selfie must not spend a vendor call")
	}
}
