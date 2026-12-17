package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// Pelaporan insiden lewat HTTP.
//
// Santunan berasal dari laporan insiden, jadi jalur ini menentukan apakah
// santunan kematian bisa ada sama sekali. Yang dikunci:
//
//  1. `victim` dan `outcome` WAJIB dikirim. Menyimpulkannya dari `category` akan
//     berarti menebak apakah korban meninggal — dan itu menentukan apakah
//     keluarga menerima santunan.
//  2. Tanpa identitas pelapor, tidak ada yang bisa ditanyai soal laporan.
//  3. Saat tidak ada santunan, respons tetap memuat alasan; null tanpa alasan
//     terbaca seperti kegagalan yang disembunyikan.

type stubIncidentSvc struct {
	domain.SafetyIncidentService
	calls   int
	lastReq domain.ReportIncidentRequest
	result  *domain.IncidentReportResult
	err     error

	listCalls  int
	lastState  string
	lastLimit  int
	lastCursor string
	listResult []domain.SafetyIncident
	listErr    error
	nextCursor string

	transitionCalls  int
	lastTarget       domain.SafetyIncidentState
	transitionResult *domain.SafetyIncident
	transitionErr    error
}

func (s *stubIncidentSvc) List(_ context.Context, state, cursor string, limit int) ([]domain.SafetyIncident, string, error) {
	s.listCalls++
	s.lastState = state
	s.lastCursor = cursor
	s.lastLimit = limit
	if s.listErr != nil {
		return nil, "", s.listErr
	}
	return s.listResult, s.nextCursor, nil
}

func (s *stubIncidentSvc) Transition(_ context.Context, incidentID uuid.UUID, target domain.SafetyIncidentState) (*domain.SafetyIncident, error) {
	s.transitionCalls++
	s.lastTarget = target
	if s.transitionErr != nil {
		return nil, s.transitionErr
	}
	if s.transitionResult != nil {
		return s.transitionResult, nil
	}
	return &domain.SafetyIncident{ID: incidentID, State: target}, nil
}

func (s *stubIncidentSvc) Report(_ context.Context, req domain.ReportIncidentRequest) (*domain.IncidentReportResult, error) {
	s.calls++
	s.lastReq = req
	if s.err != nil {
		return nil, s.err
	}
	if s.result != nil {
		return s.result, nil
	}
	return &domain.IncidentReportResult{
		Incident: &domain.SafetyIncident{
			ID:         uuid.New(),
			ReporterID: req.ReporterID,
			Category:   req.Category,
			Severity:   req.Severity,
			State:      domain.SafetyIncidentOpen,
		},
	}, nil
}

func incidentHTTPRequest(body, actor string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/incidents", strings.NewReader(body))
	if actor != "" {
		req.Header.Set("X-User-ID", actor)
	}
	return req
}

// Tanpa `outcome` -> ditolak sebelum service, karena outcome menentukan santunan.
func TestReportIncidentRequiresOutcome(t *testing.T) {
	svc := &stubIncidentSvc{}
	h := NewSafetyIncidentHandler(svc)

	body := `{"market_code":"JKT","category":"EMERGENCY_SOS","severity":"CRITICAL","victim":"driver"}`
	rec := httptest.NewRecorder()
	h.Report(rec, incidentHTTPRequest(body, uuid.New().String()))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 saat outcome tidak dikirim", rec.Code)
	}
	if svc.calls != 0 {
		t.Fatal("service dipanggil padahal outcome kosong; menebak outcome berarti menebak santunan")
	}
	if !strings.Contains(rec.Body.String(), "outcome") {
		t.Fatalf("pesan tidak menyebut field yang kurang: %s", rec.Body.String())
	}
}

// Tanpa `victim` -> ditolak.
func TestReportIncidentRequiresVictim(t *testing.T) {
	svc := &stubIncidentSvc{}
	h := NewSafetyIncidentHandler(svc)

	body := `{"market_code":"JKT","category":"EMERGENCY_SOS","severity":"CRITICAL","outcome":"death"}`
	rec := httptest.NewRecorder()
	h.Report(rec, incidentHTTPRequest(body, uuid.New().String()))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 saat victim tidak dikirim", rec.Code)
	}
	if svc.calls != 0 {
		t.Fatal("service dipanggil padahal victim kosong")
	}
}

// Tanpa identitas pelapor -> 401, tidak ada laporan tercatat.
func TestReportIncidentRequiresReporter(t *testing.T) {
	svc := &stubIncidentSvc{}
	h := NewSafetyIncidentHandler(svc)

	body := `{"market_code":"JKT","category":"EMERGENCY_SOS","severity":"CRITICAL","victim":"driver","outcome":"death"}`
	rec := httptest.NewRecorder()
	h.Report(rec, incidentHTTPRequest(body, ""))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if svc.calls != 0 {
		t.Fatal("laporan diproses tanpa identitas pelapor")
	}
}

// Jalur lengkap: kematian driver -> 201 dengan insiden dan santunan.
func TestReportIncidentCreatesDeathBenefit(t *testing.T) {
	svc := &stubIncidentSvc{}
	benefit := &domain.IncidentBenefitPayout{
		ID:            uuid.New(),
		AmountIDR:     1_000_000,
		Status:        domain.IncidentBenefitPending,
		PolicyVersion: "incident-liability-v1",
	}
	svc.result = &domain.IncidentReportResult{
		Incident: &domain.SafetyIncident{ID: uuid.New(), State: domain.SafetyIncidentOpen},
		Benefit:  benefit,
	}
	h := NewSafetyIncidentHandler(svc)
	reporter := uuid.New()

	body := `{"market_code":"JKT","category":"EMERGENCY_SOS","severity":"CRITICAL",` +
		`"victim":"driver","outcome":"death","beneficiary_user_id":"` + uuid.New().String() + `"}`
	rec := httptest.NewRecorder()
	h.Report(rec, incidentHTTPRequest(body, reporter.String()))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	if svc.lastReq.ReporterID != reporter {
		t.Fatalf("reporter = %s, want %s", svc.lastReq.ReporterID, reporter)
	}
	if svc.lastReq.Victim != domain.IncidentVictimDriver || svc.lastReq.Outcome != domain.IncidentOutcomeDeath {
		t.Fatalf("victim/outcome diteruskan sebagai %q/%q", svc.lastReq.Victim, svc.lastReq.Outcome)
	}
	body200 := rec.Body.String()
	if !strings.Contains(body200, "1000000") {
		t.Fatalf("respons tidak memuat nominal santunan: %s", body200)
	}
}

// Tanpa santunan -> 201 dengan benefit null DAN alasan.
func TestReportIncidentWithoutBenefitStillExplainsWhy(t *testing.T) {
	svc := &stubIncidentSvc{
		result: &domain.IncidentReportResult{
			Incident:      &domain.SafetyIncident{ID: uuid.New(), State: domain.SafetyIncidentOpen},
			BenefitReason: "aturan tidak menghasilkan santunan",
		},
	}
	h := NewSafetyIncidentHandler(svc)

	body := `{"market_code":"JKT","category":"EMERGENCY_SOS","severity":"HIGH","victim":"driver","outcome":"injury"}`
	rec := httptest.NewRecorder()
	h.Report(rec, incidentHTTPRequest(body, uuid.New().String()))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: insiden tetap tercatat meski tanpa santunan", rec.Code)
	}
	out := rec.Body.String()
	if !strings.Contains(out, "benefit_reason") {
		t.Fatalf("null tanpa alasan terbaca seperti kegagalan tersembunyi: %s", out)
	}
	if !strings.Contains(out, "aturan tidak menghasilkan santunan") {
		t.Fatalf("alasan tidak diteruskan: %s", out)
	}
}

// Daftar insiden: default limit 50, filter state diteruskan.
func TestListIncidentsReturnsRecentWithDefaults(t *testing.T) {
	svc := &stubIncidentSvc{listResult: []domain.SafetyIncident{
		{ID: uuid.New(), Category: "EMERGENCY_SOS", Severity: domain.SafetySeverityCritical, State: domain.SafetyIncidentOpen},
		{ID: uuid.New(), Category: "EMERGENCY_SOS", Severity: domain.SafetySeverityHigh, State: domain.SafetyIncidentResolved},
	}}
	h := NewSafetyIncidentHandler(svc)

	rec := httptest.NewRecorder()
	h.List(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/incidents", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if svc.lastLimit != 50 {
		t.Fatalf("limit = %d, want 50 (default)", svc.lastLimit)
	}
	if svc.lastState != "" {
		t.Fatalf("state = %q, want kosong (tanpa filter)", svc.lastState)
	}
	if !strings.Contains(rec.Body.String(), "EMERGENCY_SOS") {
		t.Fatalf("respons tidak memuat insiden: %s", rec.Body.String())
	}
}

// limit di luar 1-200 ditolak, tidak dibulatkan diam-diam.
func TestListIncidentsRejectsInvalidLimit(t *testing.T) {
	for _, raw := range []string{"0", "-5", "999", "abc"} {
		svc := &stubIncidentSvc{}
		h := NewSafetyIncidentHandler(svc)

		rec := httptest.NewRecorder()
		h.List(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/incidents?limit="+raw, nil))

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("limit %q: status = %d, want 400", raw, rec.Code)
		}
		if svc.listCalls != 0 {
			t.Fatalf("limit %q: service dipanggil padahal limit tidak sah", raw)
		}
	}
}

// Status tak dikenal ditolak, bukan diabaikan: filter salah ketik yang diabaikan
// akan menampilkan semua insiden dan menyesatkan admin.
func TestListIncidentsRejectsUnknownState(t *testing.T) {
	svc := &stubIncidentSvc{listErr: domain.ErrSafetyIncidentInvalid}
	h := NewSafetyIncidentHandler(svc)

	rec := httptest.NewRecorder()
	h.List(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/incidents?state=BUKAN_STATUS", nil))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 untuk status tak dikenal", rec.Code)
	}
}

// Paginasi: cursor diteruskan apa adanya, dan next_cursor dikembalikan.
func TestListIncidentsPassesCursorAndReturnsNext(t *testing.T) {
	svc := &stubIncidentSvc{
		listResult: []domain.SafetyIncident{
			{ID: uuid.New(), Category: "EMERGENCY_SOS", State: domain.SafetyIncidentOpen},
		},
		nextCursor: "cursor-halaman-2",
	}
	h := NewSafetyIncidentHandler(svc)

	rec := httptest.NewRecorder()
	h.List(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/incidents?cursor=abc123", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if svc.lastCursor != "abc123" {
		t.Fatalf("cursor diteruskan sebagai %q, want abc123", svc.lastCursor)
	}
	if !strings.Contains(rec.Body.String(), "cursor-halaman-2") {
		t.Fatalf("next_cursor tidak dikembalikan: %s", rec.Body.String())
	}
}

// Halaman terakhir: next_cursor kosong, bukan dipalsukan jadi ada.
func TestListIncidentsLastPageHasEmptyCursor(t *testing.T) {
	svc := &stubIncidentSvc{listResult: []domain.SafetyIncident{{ID: uuid.New(), State: domain.SafetyIncidentOpen}}}
	h := NewSafetyIncidentHandler(svc)

	rec := httptest.NewRecorder()
	h.List(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/incidents", nil))

	if !strings.Contains(rec.Body.String(), `"next_cursor":""`) {
		t.Fatalf("halaman terakhir harus mengembalikan next_cursor kosong: %s", rec.Body.String())
	}
}

// Transisi sah: status tujuan diteruskan dan hasilnya dikembalikan.
func TestTransitionIncidentAppliesState(t *testing.T) {
	incidentID := uuid.New()
	svc := &stubIncidentSvc{}
	h := NewSafetyIncidentHandler(svc)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/incidents/"+incidentID.String()+"/state",
		strings.NewReader(`{"state":"resolved"}`))
	req.SetPathValue("id", incidentID.String())
	rec := httptest.NewRecorder()
	h.Transition(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if svc.lastTarget != domain.SafetyIncidentResolved {
		t.Fatalf("target = %q, want RESOLVED", svc.lastTarget)
	}
}

// Transisi tidak sah -> 409, bukan 400: bentuknya benar, keadaannya yang tidak.
func TestTransitionIncidentRejectsIllegalTransition(t *testing.T) {
	incidentID := uuid.New()
	svc := &stubIncidentSvc{transitionErr: fmt.Errorf("%w: transisi OPEN -> RESOLVED tidak diizinkan", domain.ErrSafetyIncidentInvalid)}
	h := NewSafetyIncidentHandler(svc)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/incidents/"+incidentID.String()+"/state",
		strings.NewReader(`{"state":"resolved"}`))
	req.SetPathValue("id", incidentID.String())
	rec := httptest.NewRecorder()
	h.Transition(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 untuk transisi tidak sah", rec.Code)
	}
}

// Tanpa state -> 400 dan service tidak dipanggil.
func TestTransitionIncidentRequiresState(t *testing.T) {
	incidentID := uuid.New()
	svc := &stubIncidentSvc{}
	h := NewSafetyIncidentHandler(svc)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/incidents/"+incidentID.String()+"/state",
		strings.NewReader(`{}`))
	req.SetPathValue("id", incidentID.String())
	rec := httptest.NewRecorder()
	h.Transition(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if svc.transitionCalls != 0 {
		t.Fatal("service dipanggil padahal state kosong")
	}
}

// Insiden tidak ditemukan -> 404, bukan 500.
func TestTransitionIncidentNotFound(t *testing.T) {
	incidentID := uuid.New()
	svc := &stubIncidentSvc{transitionErr: domain.ErrSafetyIncidentNotFound}
	h := NewSafetyIncidentHandler(svc)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/incidents/"+incidentID.String()+"/state",
		strings.NewReader(`{"state":"acknowledged"}`))
	req.SetPathValue("id", incidentID.String())
	rec := httptest.NewRecorder()
	h.Transition(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}
