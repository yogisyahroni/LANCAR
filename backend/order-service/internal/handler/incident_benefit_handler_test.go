package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// Santunan kematian lewat HTTP: bukti penyerahan wajib.
//
// Service sudah menolak status "diterima" tanpa bukti, tetapi handler juga harus
// menolaknya SEBELUM menyentuh database. Alasannya praktis: pesan constraint SQL
// tidak bisa ditindaklanjuti admin, dan permintaan tanpa bukti tidak perlu
// mencapai penyimpanan sama sekali.
//
// Yang juga dikunci: rute ini memindahkan uang, jadi identitas pelaku wajib ada —
// tanpa `marked_by` tidak ada yang bisa ditanyai bila santunan disalahgunakan.

type stubBenefitService struct {
	domain.IncidentBenefitService
	receivedCalled bool
	receivedProof  string
	receivedBy     uuid.UUID
	disbursedBy    uuid.UUID
	listResult     []domain.IncidentBenefitPayout
	lastIncident   uuid.UUID
}

func (s *stubBenefitService) MarkReceived(_ context.Context, payoutID uuid.UUID, proofURL, proofNote string, markedBy uuid.UUID) (*domain.IncidentBenefitPayout, error) {
	s.receivedCalled = true
	s.receivedProof = proofURL
	s.receivedBy = markedBy
	return &domain.IncidentBenefitPayout{
		ID:            payoutID,
		Status:        domain.IncidentBenefitReceived,
		ProofURL:      proofURL,
		ProofNote:     proofNote,
		PolicyVersion: "incident-liability-v1",
	}, nil
}

func (s *stubBenefitService) MarkDisbursed(_ context.Context, payoutID uuid.UUID, markedBy uuid.UUID) (*domain.IncidentBenefitPayout, error) {
	s.disbursedBy = markedBy
	return &domain.IncidentBenefitPayout{ID: payoutID, Status: domain.IncidentBenefitDisbursed, DisbursedAt: ptrTime(time.Now())}, nil
}

func (s *stubBenefitService) ListByIncident(_ context.Context, incidentID uuid.UUID) ([]domain.IncidentBenefitPayout, error) {
	s.lastIncident = incidentID
	return s.listResult, nil
}

func ptrTime(t time.Time) *time.Time { return &t }

func benefitRequest(method, path, body, actor string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if actor != "" {
		req.Header.Set("X-User-ID", actor)
	}
	// PathValue hanya terisi oleh router; di test diisi manual agar handler
	// menguji logikanya sendiri, bukan perilaku mux.
	return req
}

// Tanpa bukti -> 422 dan service TIDAK dipanggil.
func TestMarkReceivedRejectsEmptyProofAtHTTPLayer(t *testing.T) {
	svc := &stubBenefitService{}
	h := NewIncidentBenefitHandler(svc)
	payoutID := uuid.New()

	req := benefitRequest(http.MethodPost, "/api/v1/admin/incidents/benefits/"+payoutID.String()+"/receive",
		`{"proof_url":"   ","proof_note":"tanpa bukti"}`, uuid.New().String())
	req.SetPathValue("id", payoutID.String())
	rec := httptest.NewRecorder()

	h.MarkReceived(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 untuk bukti kosong", rec.Code)
	}
	if svc.receivedCalled {
		t.Fatal("service dipanggil padahal bukti kosong; permintaan tidak boleh mencapai penyimpanan")
	}
}

// Dengan bukti -> service dipanggil, bukti diteruskan, dan pelaku tercatat.
func TestMarkReceivedPassesProofAndActor(t *testing.T) {
	svc := &stubBenefitService{}
	h := NewIncidentBenefitHandler(svc)
	payoutID, actor := uuid.New(), uuid.New()

	req := benefitRequest(http.MethodPost, "/api/v1/admin/incidents/benefits/"+payoutID.String()+"/receive",
		`{"proof_url":"https://cdn.example.test/berita-acara.pdf","proof_note":"diserahkan ke keluarga"}`, actor.String())
	req.SetPathValue("id", payoutID.String())
	rec := httptest.NewRecorder()

	h.MarkReceived(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if svc.receivedProof != "https://cdn.example.test/berita-acara.pdf" {
		t.Fatalf("bukti diteruskan sebagai %q", svc.receivedProof)
	}
	if svc.receivedBy != actor {
		t.Fatalf("marked_by = %s, want %s (tindakan uang harus punya pelaku)", svc.receivedBy, actor)
	}
}

// Tanpa identitas -> 401 dan tidak ada perubahan apa pun.
func TestMarkReceivedRequiresActor(t *testing.T) {
	svc := &stubBenefitService{}
	h := NewIncidentBenefitHandler(svc)
	payoutID := uuid.New()

	req := benefitRequest(http.MethodPost, "/api/v1/admin/incidents/benefits/"+payoutID.String()+"/receive",
		`{"proof_url":"https://cdn.example.test/ba.pdf"}`, "")
	req.SetPathValue("id", payoutID.String())
	rec := httptest.NewRecorder()

	h.MarkReceived(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if svc.receivedCalled {
		t.Fatal("service dipanggil tanpa identitas pelaku")
	}
}

// Error domain dipetakan ke status yang tepat, bukan 500 generik.
func TestBenefitErrorMapping(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"not found", domain.ErrIncidentBenefitNotFound, http.StatusNotFound},
		{"proof required", domain.ErrIncidentBenefitProofRequired, http.StatusUnprocessableEntity},
		{"duplicate", domain.ErrIncidentBenefitExists, http.StatusConflict},
		{"invalid", domain.ErrIncidentBenefitInvalid, http.StatusBadRequest},
		{"unknown", errors.New("boom"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewIncidentBenefitHandler(&stubBenefitService{})
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/incidents/x/benefits", nil)
			h.writeServiceError(rec, req, tc.err)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

// List mengembalikan santunan insiden yang diminta.
func TestListByIncidentReturnsPayouts(t *testing.T) {
	incidentID := uuid.New()
	svc := &stubBenefitService{listResult: []domain.IncidentBenefitPayout{{
		ID: uuid.New(), IncidentID: incidentID, AmountIDR: 1_000_000,
		Status: domain.IncidentBenefitPending, PolicyVersion: "incident-liability-v1",
	}}}
	h := NewIncidentBenefitHandler(svc)

	req := benefitRequest(http.MethodGet, "/api/v1/admin/incidents/"+incidentID.String()+"/benefits", "", uuid.New().String())
	req.SetPathValue("id", incidentID.String())
	rec := httptest.NewRecorder()

	h.ListByIncident(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if svc.lastIncident != incidentID {
		t.Fatalf("incident dibaca = %s, want %s", svc.lastIncident, incidentID)
	}
	if !strings.Contains(rec.Body.String(), "1000000") {
		t.Fatalf("respons tidak memuat nominal santunan: %s", rec.Body.String())
	}
}
