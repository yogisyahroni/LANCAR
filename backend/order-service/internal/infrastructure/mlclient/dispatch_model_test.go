package mlclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"tembus/order-service/internal/domain"
)

// TestETADispatchModelAgainstLiveGateway runs the real client against a running
// gateway. Opt in with ML_INTEGRATION_URL and INTERNAL_API_KEY:
//
//	ML_INTEGRATION_URL=http://localhost:18080/api/v1/internal/ml go test -run LiveGateway ./internal/infrastructure/mlclient
func TestETADispatchModelAgainstLiveGateway(t *testing.T) {
	base := os.Getenv("ML_INTEGRATION_URL")
	if base == "" {
		t.Skip("ML_INTEGRATION_URL not set")
	}
	output, err := NewETADispatchModel(base).Predict(
		context.Background(),
		domain.DispatchCandidateInput{CandidateID: "c-live", DistanceKM: 4.2},
	)
	if err != nil {
		t.Fatalf("live eta call: %v", err)
	}
	if output.ETAMinutes <= 0 || output.ModelVersion == "" {
		t.Fatalf("unusable live output: %+v", output)
	}
	t.Logf("live eta minutes=%.3f version=%s source=%s", output.ETAMinutes, output.ModelVersion, output.Source)
}

func TestETADispatchModelServesArrivalLeg(t *testing.T) {
	t.Setenv("INTERNAL_API_KEY", "test-key")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/predict/eta" || r.Header.Get("X-Internal-Api-Key") != "test-key" {
			t.Errorf("unexpected request path=%s key=%s", r.URL.Path, r.Header.Get("X-Internal-Api-Key"))
		}
		var req etaRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if req.DistanceMeters != 1200 {
			t.Errorf("expected 1200 meters, got %f", req.DistanceMeters)
		}
		_ = json.NewEncoder(w).Encode(etaResponse{ETASeconds: 600, ETAMinutes: 10, ModelVersion: "eta-2026-v1", DecisionSource: "model"})
	}))
	defer server.Close()

	output, err := NewETADispatchModel(server.URL).Predict(context.Background(), domain.DispatchCandidateInput{CandidateID: "c-1", DistanceKM: 1.2})
	if err != nil {
		t.Fatalf("predict: %v", err)
	}
	if output.ETAMinutes != 10 || output.ModelVersion != "eta-2026-v1" || output.Source != "model" {
		t.Fatalf("unexpected output: %+v", output)
	}
}

func TestETADispatchModelFailsSoRulesStayAuthoritative(t *testing.T) {
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failing.Close()
	if _, err := NewETADispatchModel(failing.URL).Predict(context.Background(), domain.DispatchCandidateInput{DistanceKM: 1}); err == nil {
		t.Fatal("expected error on non-200 response")
	}

	degenerate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(etaResponse{ETASeconds: 0, ETAMinutes: 0, ModelVersion: "eta-2026-v1", DecisionSource: "model"})
	}))
	defer degenerate.Close()
	if _, err := NewETADispatchModel(degenerate.URL).Predict(context.Background(), domain.DispatchCandidateInput{DistanceKM: 1}); err == nil {
		t.Fatal("expected error on non-positive eta")
	}
}
