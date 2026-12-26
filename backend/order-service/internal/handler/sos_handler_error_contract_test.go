package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// sosErrorStub returns a fixed error from every write method, so the handler's
// error contract can be exercised without a service or a database.
type sosErrorStub struct {
	err error
}

func (s sosErrorStub) TriggerSOS(context.Context, domain.SosTriggerRequest) (uuid.UUID, error) {
	return uuid.Nil, s.err
}

func (s sosErrorStub) AcceptSOS(context.Context, domain.SosAcceptRequest) (*domain.SosIncident, error) {
	return nil, s.err
}

func (s sosErrorStub) SubmitHelperReport(context.Context, domain.SosSubmitReportRequest) error {
	return s.err
}

func (s sosErrorStub) CheckAndResolveConsensus(context.Context, uuid.UUID) error { return s.err }

func (s sosErrorStub) CloseStaleIncidents(context.Context) error { return s.err }

func (s sosErrorStub) MarkAsTampered(context.Context, domain.SosTamperRequest) error { return s.err }

func (s sosErrorStub) ArriveAtSOS(context.Context, domain.SosArriveRequest) error { return s.err }

// sosErrorRequest builds a POST whose context already carries the authenticated
// user, so the handler reaches the service call it is being tested for.
func sosErrorRequest(t *testing.T, body string) *http.Request {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/couriers/sos/arrive", strings.NewReader(body))
	userID := uuid.New().String()
	return r.WithContext(context.WithValue(r.Context(), middleware.UserIDKey, userID))
}

// TestSosHandlerMapsAuthorizationRefusalToForbidden pins the error contract for
// an authorization refusal.
//
// Every SOS handler used to end with WriteInternalError, so a caller who was not
// entitled to an incident received 500 "internal error". That is wrong twice: the
// client is told to retry something that will never succeed, and the mobile app
// cannot distinguish "you may not do this" from "the server is broken". The
// refusal is real and already refuses - only its status is wrong.
func TestSosHandlerMapsAuthorizationRefusalToForbidden(t *testing.T) {
	h := NewSosHandler(sosErrorStub{err: domain.ErrSosNotAssignedCourier})
	rec := httptest.NewRecorder()

	h.ArriveAtSOS(rec, sosErrorRequest(t, `{"incident_id":"`+uuid.New().String()+`"}`))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("authorization refusal returned %d, want 403; body=%s", rec.Code, rec.Body.String())
	}
}

// TestSosHandlerMapsResolvedIncidentToConflict pins the state-conflict mapping: an
// incident that is already resolved is a 409, not a 500.
func TestSosHandlerMapsResolvedIncidentToConflict(t *testing.T) {
	h := NewSosHandler(sosErrorStub{err: domain.ErrSosIncidentResolved})
	rec := httptest.NewRecorder()

	h.SubmitHelperReport(rec, sosErrorRequest(t, `{"incident_id":"`+uuid.New().String()+`","verdict":"REAL"}`))

	if rec.Code != http.StatusConflict {
		t.Fatalf("resolved incident returned %d, want 409; body=%s", rec.Code, rec.Body.String())
	}
}

// TestSosHandlerMapsFullHelperQuotaToConflict: the quota is a state limit, so it is
// a 409 too. It used to leak the internal Indonesian message "kuota penolong penuh
// (max 5)" straight to the client.
func TestSosHandlerMapsFullHelperQuotaToConflict(t *testing.T) {
	h := NewSosHandler(sosErrorStub{err: domain.ErrSosHelperQuotaFull})
	rec := httptest.NewRecorder()

	h.AcceptSOS(rec, sosErrorRequest(t, `{"incident_id":"`+uuid.New().String()+`"}`))

	if rec.Code != http.StatusConflict {
		t.Fatalf("full helper quota returned %d, want 409; body=%s", rec.Code, rec.Body.String())
	}
}

// TestSosHandlerDoesNotLeakInternalErrorText: an unexpected error must still be a
// 500 whose body does not carry the internal error text, since database and
// plumbing messages can name tables, columns and hosts.
func TestSosHandlerDoesNotLeakInternalErrorText(t *testing.T) {
	const secret = "pq: relation \"sos_helpers_internal\" does not exist"
	h := NewSosHandler(sosErrorStub{err: errors.New(secret)})
	rec := httptest.NewRecorder()

	h.ArriveAtSOS(rec, sosErrorRequest(t, `{"incident_id":"`+uuid.New().String()+`"}`))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("unexpected error returned %d, want 500; body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]interface{}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if strings.Contains(rec.Body.String(), "sos_helpers_internal") {
		t.Fatalf("internal error text leaked to the client: %s", rec.Body.String())
	}
}
