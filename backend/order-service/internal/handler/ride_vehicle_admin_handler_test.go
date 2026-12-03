package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

type fakeRideVehicleRepo struct {
	models    []domain.RideCatalogModel
	addErr    error
	added     *domain.RideCatalogModel
	override  *domain.RideVehicleClassification
	verifyErr error
	verifyArg string
}

func (f *fakeRideVehicleRepo) CatalogModels(context.Context, string, bool) ([]domain.RideCatalogModel, error) {
	return f.models, nil
}

func (f *fakeRideVehicleRepo) AddCatalogModel(_ context.Context, m domain.RideCatalogModel, _ *uuid.UUID) (*domain.RideCatalogModel, error) {
	if f.addErr != nil {
		return nil, f.addErr
	}
	f.added = &m
	return &m, nil
}

func (f *fakeRideVehicleRepo) CurrentServiceClassRules(context.Context) ([]domain.RideServiceClassRule, error) {
	return nil, nil
}

func (f *fakeRideVehicleRepo) ClassifyAndStore(context.Context, uuid.UUID, uuid.UUID) (*domain.RideVehicleClassification, error) {
	return nil, nil
}

func (f *fakeRideVehicleRepo) OverrideServiceClass(context.Context, uuid.UUID, uuid.UUID, string, string) (*domain.RideVehicleClassification, error) {
	return f.override, nil
}

func (f *fakeRideVehicleRepo) SetVerificationStatus(_ context.Context, _ uuid.UUID, _ uuid.UUID, status string) (*domain.RideVehicleClassification, error) {
	f.verifyArg = status
	return nil, f.verifyErr
}

func (f *fakeRideVehicleRepo) RideEligibleVehicles(context.Context, string, int) ([]domain.RideEligibleVehicle, error) {
	return nil, nil
}

func rideAdminRequest(t *testing.T, method, target, body, actor, id string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	ctx := req.Context()
	if actor != "" {
		ctx = context.WithValue(ctx, middleware.UserIDKey, actor)
	}
	if id != "" {
		req.SetPathValue("id", id)
	}
	return req.WithContext(ctx)
}

func TestRideVehicleAdminListCatalogModels(t *testing.T) {
	h := NewRideVehicleAdminHandler(&fakeRideVehicleRepo{models: []domain.RideCatalogModel{{ID: uuid.New(), Brand: "Honda"}}})
	rec := httptest.NewRecorder()
	h.ListCatalogModels(rec, rideAdminRequest(t, http.MethodGet, "/api/v1/admin/ride/vehicle-catalog", "", "", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRideVehicleAdminCreateRejectsInvalidBody(t *testing.T) {
	h := NewRideVehicleAdminHandler(&fakeRideVehicleRepo{})
	rec := httptest.NewRecorder()
	h.CreateCatalogModel(rec, rideAdminRequest(t, http.MethodPost, "/api/v1/admin/ride/vehicle-catalog",
		`{"brand":"","model":"","vehicle_type":"MOTOR"}`, uuid.NewString(), ""))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRideVehicleAdminCreateDefaultsActive(t *testing.T) {
	repo := &fakeRideVehicleRepo{}
	h := NewRideVehicleAdminHandler(repo)
	rec := httptest.NewRecorder()
	h.CreateCatalogModel(rec, rideAdminRequest(t, http.MethodPost, "/api/v1/admin/ride/vehicle-catalog",
		`{"brand":"Honda","model":"BeAT","vehicle_type":"MOTOR","powertrain":"ICE","engine_cc":110}`, uuid.NewString(), ""))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.added == nil || !repo.added.Active {
		t.Fatalf("expected active model to be stored, got %+v", repo.added)
	}
}

func TestRideVehicleAdminRequiresActor(t *testing.T) {
	h := NewRideVehicleAdminHandler(&fakeRideVehicleRepo{})
	rec := httptest.NewRecorder()
	h.OverrideServiceClass(rec, rideAdminRequest(t, http.MethodPost, "/api/v1/admin/ride/vehicles/x/service-class",
		`{"service_class":"RH_MOTOR_HEMAT","reason":"manual"}`, "", uuid.NewString()))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRideVehicleAdminSetVerificationPassesStatus(t *testing.T) {
	repo := &fakeRideVehicleRepo{verifyErr: errors.New("unknown status")}
	h := NewRideVehicleAdminHandler(repo)
	rec := httptest.NewRecorder()
	h.SetVerificationStatus(rec, rideAdminRequest(t, http.MethodPost, "/api/v1/admin/ride/vehicles/x/verification",
		`{"status":"BOGUS"}`, uuid.NewString(), uuid.NewString()))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.verifyArg != "BOGUS" {
		t.Fatalf("expected raw status forwarded for normalisation, got %q", repo.verifyArg)
	}
}
