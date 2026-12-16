package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
)

// L8 — pendaftaran jaminan sosial kurir.
//
// Handler `EnrollBPJSTK` sebelumnya hanya stub: ia mengembalikan 503
// FEATURE_COMING_SOON dan tidak pernah memanggil service, sehingga satu-satunya
// jalur pendaftaran jaminan sosial kurir tidak ada sama sekali. Tabel
// `courier_insurance` berisi 0 baris sejak dibuat, yang mengonfirmasi hal itu.
//
// Dua hal yang dikunci test ini, karena keduanya menentukan apakah pendaftaran
// boleh dipercaya sebagai dasar sebelum aturan "pengemudi terluka tidak
// ditanggung" ditampilkan kepada pengemudi:
//
//  1. pendaftaran BENAR-BENAR terjadi (service dipanggil dengan courier_profiles.id,
//     bukan user id yang dikirim klien);
//  2. pengguna yang bukan kurir tidak dapat mendaftarkan siapa pun.

type fakeEnrolmentService struct {
	domain.InsuranceService
	enrolled   []uuid.UUID
	enrolledBy *domain.CourierInsurance
	err        error
}

func (f *fakeEnrolmentService) EnrollBPJSTK(_ context.Context, courierID uuid.UUID) (*domain.CourierInsurance, error) {
	f.enrolled = append(f.enrolled, courierID)
	if f.err != nil {
		return nil, f.err
	}
	ins := &domain.CourierInsurance{
		CourierID: courierID,
		Type:      "bpjs_tk",
		Status:    domain.InsuranceStatusPendingProviderActivation,
	}
	f.enrolledBy = ins
	return ins, nil
}

type fakeCourierLookup struct {
	courierForUser map[uuid.UUID]uuid.UUID
	err            error
}

func (f *fakeCourierLookup) GetCourierIDByUserID(_ context.Context, userID string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	parsed, err := uuid.Parse(userID)
	if err != nil {
		return "", nil
	}
	if cid, ok := f.courierForUser[parsed]; ok {
		return cid.String(), nil
	}
	return "", nil
}

func newEnrolmentHandler(svc *fakeEnrolmentService, lookup *fakeCourierLookup) *InsuranceHandler {
	return NewInsuranceHandlerWithCourierLookup(svc, lookup)
}

func enrolmentRequest(userID string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/insurance/enroll-bpjs", nil)
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	return req
}

// Pendaftaran harus benar-benar terjadi dan memakai courier_profiles.id.
func TestEnrollBPJSTKEnrolsTheAuthenticatedCourier(t *testing.T) {
	userID, courierID := uuid.New(), uuid.New()
	svc := &fakeEnrolmentService{}
	lookup := &fakeCourierLookup{courierForUser: map[uuid.UUID]uuid.UUID{userID: courierID}}
	h := newEnrolmentHandler(svc, lookup)

	rec := httptest.NewRecorder()
	h.EnrollBPJSTK(rec, enrolmentRequest(userID.String()))

	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s), want 201/200 — pendaftaran tidak boleh berakhir sebagai stub", rec.Code, rec.Body.String())
	}
	if len(svc.enrolled) != 1 {
		t.Fatalf("service dipanggil %d kali, want 1 — pendaftaran tidak terjadi", len(svc.enrolled))
	}
	if svc.enrolled[0] != courierID {
		t.Fatalf("courier id = %s, want %s (courier_profiles.id, bukan user id mentah)", svc.enrolled[0], courierID)
	}
}

// Pengguna yang bukan kurir tidak boleh mendaftarkan siapa pun.
func TestEnrollBPJSTKRejectsNonCourier(t *testing.T) {
	userID := uuid.New()
	svc := &fakeEnrolmentService{}
	lookup := &fakeCourierLookup{courierForUser: map[uuid.UUID]uuid.UUID{}}
	h := newEnrolmentHandler(svc, lookup)

	rec := httptest.NewRecorder()
	h.EnrollBPJSTK(rec, enrolmentRequest(userID.String()))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 untuk pengguna tanpa profil kurir", rec.Code)
	}
	if len(svc.enrolled) != 0 {
		t.Fatalf("service dipanggil untuk pengguna yang bukan kurir: %v", svc.enrolled)
	}
}

// Tanpa identitas sah, tidak ada pendaftaran.
func TestEnrollBPJSTKRejectsInvalidIdentity(t *testing.T) {
	for _, id := range []string{"", "bukan-uuid"} {
		svc := &fakeEnrolmentService{}
		lookup := &fakeCourierLookup{courierForUser: map[uuid.UUID]uuid.UUID{}}
		h := newEnrolmentHandler(svc, lookup)

		rec := httptest.NewRecorder()
		h.EnrollBPJSTK(rec, enrolmentRequest(id))

		if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusBadRequest {
			t.Fatalf("id %q: status = %d, want 401/400", id, rec.Code)
		}
		if len(svc.enrolled) != 0 {
			t.Fatalf("id %q: pendaftaran berjalan tanpa identitas sah", id)
		}
	}
}

// Kegagalan penyimpanan harus dilaporkan, bukan disamarkan sebagai sukses.
func TestEnrollBPJSTKReportsStorageFailure(t *testing.T) {
	userID, courierID := uuid.New(), uuid.New()
	svc := &fakeEnrolmentService{err: errors.New("unique violation")}
	lookup := &fakeCourierLookup{courierForUser: map[uuid.UUID]uuid.UUID{userID: courierID}}
	h := newEnrolmentHandler(svc, lookup)

	rec := httptest.NewRecorder()
	h.EnrollBPJSTK(rec, enrolmentRequest(userID.String()))

	if rec.Code < 400 {
		t.Fatalf("status = %d, want >= 400 saat penyimpanan gagal", rec.Code)
	}
}
