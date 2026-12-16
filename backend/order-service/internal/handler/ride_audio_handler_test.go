package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// F8: audio recording endpoints. Identity always comes from the session, so
// every refusal test also asserts the service was never called.

const (
	rideAudioPathOrderID  = "b67c69b8-0000-4000-8000-0000000000b1"
	rideAudioPathCustomer = "f567a612-8272-4c04-b42b-8f1f80817018"
	rideAudioPathCourier  = "9d1e822e-9142-4f00-bf37-f1482e806ca2"
	rideAudioPathIncident = "5c7f2f0e-0000-4000-8000-0000000000c1"
)

type rideAudioServiceStub struct {
	calls      int
	userID     string
	orderID    string
	incidentID string
	purpose    domain.RideAudioPurpose
	consent    domain.RideAudioConsentRequest
	upload     domain.RideAudioUploadRequest
	session    domain.RideAudioSession
	view       domain.RideAudioStatusView
	result     domain.RideAudioPlaybackResult
	err        error
}

func (s *rideAudioServiceStub) SubmitRideAudioConsent(_ context.Context, userID, orderID string, req domain.RideAudioConsentRequest) error {
	s.calls++
	s.userID, s.orderID, s.consent = userID, orderID, req
	return s.err
}

func (s *rideAudioServiceStub) StartRideAudioRecording(_ context.Context, userID, orderID string) (domain.RideAudioSession, error) {
	s.calls++
	s.userID, s.orderID = userID, orderID
	return s.session, s.err
}

func (s *rideAudioServiceStub) UploadRideAudioRecording(_ context.Context, userID, orderID string, req domain.RideAudioUploadRequest) error {
	s.calls++
	s.userID, s.orderID, s.upload = userID, orderID, req
	return s.err
}

func (s *rideAudioServiceStub) GetRideAudioStatus(_ context.Context, userID, orderID string) (domain.RideAudioStatusView, error) {
	s.calls++
	s.userID, s.orderID = userID, orderID
	return s.view, s.err
}

func (s *rideAudioServiceStub) AttachRideAudioIncident(_ context.Context, userID, orderID, incidentID string) error {
	s.calls++
	s.userID, s.orderID, s.incidentID = userID, orderID, incidentID
	return s.err
}

func (s *rideAudioServiceStub) PlayRideAudio(_ context.Context, userID, orderID string, purpose domain.RideAudioPurpose) (domain.RideAudioPlaybackResult, error) {
	s.calls++
	s.userID, s.orderID, s.purpose = userID, orderID, purpose
	return s.result, s.err
}

func rideAudioRequest(method, target, userID, body string) *http.Request {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
	}
	req.SetPathValue("id", rideAudioPathOrderID)
	ctx := req.Context()
	if userID != "" {
		ctx = context.WithValue(ctx, middleware.UserIDKey, userID)
	}
	return req.WithContext(ctx)
}

func rideAudioUploadRequest(userID string, body string) *http.Request {
	req := rideAudioRequest(http.MethodPost, "/api/v1/courier/orders/"+rideAudioPathOrderID+"/audio", userID, body)
	req.Header.Set("X-Recorded-At", time.Now().UTC().Format(time.RFC3339))
	req.Header.Set("X-Recording-Duration-Seconds", "30")
	req.Header.Set("Content-Type", "audio/mp4")
	return req
}

func TestRideAudioConsentHandlerRecords(t *testing.T) {
	stub := &rideAudioServiceStub{}
	h := NewRideAudioHandler(stub)

	w := httptest.NewRecorder()
	h.Consent(w, rideAudioRequest(http.MethodPost, "/api/v1/ride/orders/"+rideAudioPathOrderID+"/audio/consent",
		rideAudioPathCustomer, `{"party":"CUSTOMER","policy_version":"2026-12-01"}`))

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, mau 201; body=%s", w.Code, w.Body.String())
	}
	if stub.userID != rideAudioPathCustomer || stub.orderID != rideAudioPathOrderID {
		t.Fatalf("dipanggil untuk %s/%s", stub.userID, stub.orderID)
	}
	if stub.consent.Party != domain.RideAudioPartyCustomer || stub.consent.PolicyVersion != "2026-12-01" {
		t.Fatalf("consent = %+v", stub.consent)
	}
}

func TestRideAudioConsentHandlerRejectsMissingIdentityAndBody(t *testing.T) {
	stub := &rideAudioServiceStub{}
	h := NewRideAudioHandler(stub)

	w := httptest.NewRecorder()
	h.Consent(w, rideAudioRequest(http.MethodPost, "/api/v1/ride/orders/"+rideAudioPathOrderID+"/audio/consent", "", `{"party":"CUSTOMER"}`))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("tanpa sesi: status = %d, mau 401", w.Code)
	}

	w = httptest.NewRecorder()
	h.Consent(w, rideAudioRequest(http.MethodPost, "/api/v1/ride/orders/"+rideAudioPathOrderID+"/audio/consent", rideAudioPathCustomer, "bukan json"))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("body rusak: status = %d, mau 400", w.Code)
	}
	if stub.calls != 0 {
		t.Fatalf("service dipanggil %d kali untuk permintaan yang ditolak", stub.calls)
	}
}

func TestRideAudioHandlerMapsSentinels(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code int
		body string
	}{
		{"disabled", domain.ErrRideAudioDisabled, http.StatusForbidden, "RIDE_AUDIO_DISABLED"},
		{"bukan pihak", domain.ErrForbidden, http.StatusForbidden, "RIDE_AUDIO_FORBIDDEN"},
		{"tidak ada", domain.ErrNotFound, http.StatusNotFound, "RIDE_AUDIO_NOT_FOUND"},
		{"consent kurang", domain.ErrRideAudioConsentMissing, http.StatusConflict, "RIDE_AUDIO_CONSENT_REQUIRED"},
		{"duplikat", domain.ErrConflict, http.StatusConflict, "RIDE_AUDIO_CONFLICT"},
		{"tidak bisa diputar", domain.ErrRideAudioNotPlayable, http.StatusConflict, "RIDE_AUDIO_NOT_PLAYABLE"},
		{"input salah", domain.ErrRideAudioInvalidInput, http.StatusBadRequest, "RIDE_AUDIO_INVALID"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewRideAudioHandler(&rideAudioServiceStub{err: tc.err})
			w := httptest.NewRecorder()
			h.Start(w, rideAudioRequest(http.MethodPost, "/api/v1/courier/orders/"+rideAudioPathOrderID+"/audio/start", rideAudioPathCourier, ""))
			if w.Code != tc.code {
				t.Fatalf("status = %d, mau %d", w.Code, tc.code)
			}
			if !strings.Contains(w.Body.String(), tc.body) {
				t.Fatalf("body = %s, mau memuat %s", w.Body.String(), tc.body)
			}
		})
	}
}

func TestRideAudioStatusHandlerReturnsView(t *testing.T) {
	stub := &rideAudioServiceStub{view: domain.RideAudioStatusView{Enabled: true, CustomerConsented: true, CourierConsented: true}}
	h := NewRideAudioHandler(stub)

	w := httptest.NewRecorder()
	h.Status(w, rideAudioRequest(http.MethodGet, "/api/v1/ride/orders/"+rideAudioPathOrderID+"/audio", rideAudioPathCustomer, ""))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, mau 200; body=%s", w.Code, w.Body.String())
	}
	if stub.userID != rideAudioPathCustomer {
		t.Fatalf("user = %s", stub.userID)
	}
	if !strings.Contains(w.Body.String(), `"customer_consented":true`) {
		t.Fatalf("body = %s", w.Body.String())
	}
}

func TestRideAudioStartHandlerCreatesSession(t *testing.T) {
	stub := &rideAudioServiceStub{session: domain.RideAudioSession{
		OrderID: rideAudioPathOrderID, CourierID: rideAudioPathCourier, Status: domain.RideAudioStatusRecording,
	}}
	h := NewRideAudioHandler(stub)

	w := httptest.NewRecorder()
	h.Start(w, rideAudioRequest(http.MethodPost, "/api/v1/courier/orders/"+rideAudioPathOrderID+"/audio/start", rideAudioPathCourier, ""))

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, mau 201; body=%s", w.Code, w.Body.String())
	}
	if stub.userID != rideAudioPathCourier {
		t.Fatalf("courier = %s", stub.userID)
	}
	if !strings.Contains(w.Body.String(), string(domain.RideAudioStatusRecording)) {
		t.Fatalf("body = %s", w.Body.String())
	}
}

func TestRideAudioUploadHandlerStoresRawBody(t *testing.T) {
	stub := &rideAudioServiceStub{}
	h := NewRideAudioHandler(stub)

	w := httptest.NewRecorder()
	h.Upload(w, rideAudioUploadRequest(rideAudioPathCourier, "audio-bytes"))

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, mau 201; body=%s", w.Code, w.Body.String())
	}
	if string(stub.upload.Audio) != "audio-bytes" {
		t.Fatalf("audio = %q", stub.upload.Audio)
	}
	if stub.upload.DurationSeconds != 30 || stub.upload.ContentType != "audio/mp4" {
		t.Fatalf("upload = %+v", stub.upload)
	}
	if stub.upload.RecordedAt.IsZero() {
		t.Fatal("recorded_at nol")
	}
}

func TestRideAudioUploadHandlerRejectsBadHeaders(t *testing.T) {
	h := NewRideAudioHandler(&rideAudioServiceStub{})

	req := rideAudioUploadRequest(rideAudioPathCourier, "x")
	req.Header.Set("X-Recorded-At", "kemarin")
	w := httptest.NewRecorder()
	h.Upload(w, req)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "RIDE_AUDIO_RECORDED_AT_INVALID") {
		t.Fatalf("recorded_at: status = %d body=%s", w.Code, w.Body.String())
	}

	for _, value := range []string{"", "0", "-5", "abc"} {
		req = rideAudioUploadRequest(rideAudioPathCourier, "x")
		req.Header.Set("X-Recording-Duration-Seconds", value)
		w = httptest.NewRecorder()
		h.Upload(w, req)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "RIDE_AUDIO_DURATION_INVALID") {
			t.Fatalf("durasi %q: status = %d body=%s", value, w.Code, w.Body.String())
		}
	}
}

func TestRideAudioUploadHandlerRejectsUnreadableBody(t *testing.T) {
	h := NewRideAudioHandler(&rideAudioServiceStub{})

	req := rideAudioUploadRequest(rideAudioPathCourier, "")
	req.Body = io.NopCloser(iotest.ErrReader(errors.New("putus")))
	w := httptest.NewRecorder()
	h.Upload(w, req)

	if w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), "RIDE_AUDIO_TOO_LARGE") {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
}

func TestRideAudioAttachIncidentHandlerLinks(t *testing.T) {
	stub := &rideAudioServiceStub{}
	h := NewRideAudioHandler(stub)

	w := httptest.NewRecorder()
	h.AttachIncident(w, rideAudioRequest(http.MethodPost, "/api/v1/admin/ride/orders/"+rideAudioPathOrderID+"/audio/incident",
		"admin-1", `{"incident_id":"`+rideAudioPathIncident+`"}`))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, mau 200; body=%s", w.Code, w.Body.String())
	}
	if stub.incidentID != rideAudioPathIncident || stub.userID != "admin-1" {
		t.Fatalf("attach = %s oleh %s", stub.incidentID, stub.userID)
	}
}

func TestRideAudioAttachIncidentHandlerRejectsBadBody(t *testing.T) {
	h := NewRideAudioHandler(&rideAudioServiceStub{})
	w := httptest.NewRecorder()
	h.AttachIncident(w, rideAudioRequest(http.MethodPost, "/api/v1/admin/ride/orders/"+rideAudioPathOrderID+"/audio/incident", "admin-1", "{"))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, mau 400", w.Code)
	}
}

func TestRideAudioPlaybackHandlerReturnsBytesWithNoStore(t *testing.T) {
	stub := &rideAudioServiceStub{result: domain.RideAudioPlaybackResult{
		Audio: []byte("rekaman"), ContentType: "audio/mp4",
	}}
	h := NewRideAudioHandler(stub)

	w := httptest.NewRecorder()
	h.Playback(w, rideAudioRequest(http.MethodGet,
		"/api/v1/admin/ride/orders/"+rideAudioPathOrderID+"/audio/playback?purpose=incident_review", "admin-1", ""))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, mau 200; body=%s", w.Code, w.Body.String())
	}
	if w.Body.String() != "rekaman" {
		t.Fatalf("body = %q", w.Body.String())
	}
	if stub.purpose != domain.RideAudioPurposeIncidentReview {
		t.Fatalf("purpose = %q", stub.purpose)
	}
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("header = %v", w.Header())
	}
}

func TestRideAudioPlaybackHandlerRejectsAdvertisingPurpose(t *testing.T) {
	h := NewRideAudioHandler(&rideAudioServiceStub{err: domain.ErrRideAudioPurposeForbidden})
	w := httptest.NewRecorder()
	h.Playback(w, rideAudioRequest(http.MethodGet,
		"/api/v1/admin/ride/orders/"+rideAudioPathOrderID+"/audio/playback?purpose=advertising", "admin-1", ""))

	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "RIDE_AUDIO_PURPOSE_FORBIDDEN") {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
}
