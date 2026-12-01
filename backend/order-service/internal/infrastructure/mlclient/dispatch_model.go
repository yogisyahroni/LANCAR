package mlclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"tembus/order-service/internal/domain"
)

// ETADispatchModel serves courier arrival estimates from ml-service. It is the
// only model wired into dispatch scoring: the request carries just the
// courier-to-pickup distance, and any failure returns an error so the caller
// keeps the deterministic rule score.
type ETADispatchModel struct {
	baseURL string
	client  *http.Client
}

func NewETADispatchModel(baseURL string) *ETADispatchModel {
	return &ETADispatchModel{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: 2 * time.Second},
	}
}

type etaRequest struct {
	DistanceMeters float64 `json:"distance_meters"`
}

type etaResponse struct {
	ETASeconds     float64 `json:"eta_seconds"`
	ETAMinutes     float64 `json:"eta_minutes"`
	ModelVersion   string  `json:"model_version"`
	DecisionSource string  `json:"decision_source"`
}

func (m *ETADispatchModel) Predict(ctx context.Context, input domain.DispatchCandidateInput) (domain.DispatchModelOutput, error) {
	body, err := json.Marshal(etaRequest{DistanceMeters: input.DistanceKM * 1000})
	if err != nil {
		return domain.DispatchModelOutput{}, fmt.Errorf("encode eta request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.baseURL+"/predict/eta", bytes.NewReader(body))
	if err != nil {
		return domain.DispatchModelOutput{}, fmt.Errorf("build eta request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Api-Key", os.Getenv("INTERNAL_API_KEY"))

	resp, err := m.client.Do(req)
	if err != nil {
		return domain.DispatchModelOutput{}, fmt.Errorf("eta call failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return domain.DispatchModelOutput{}, fmt.Errorf("eta call status %d", resp.StatusCode)
	}

	var payload etaResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return domain.DispatchModelOutput{}, fmt.Errorf("decode eta response: %w", err)
	}
	if payload.ETASeconds < 0 || payload.ETASeconds > 24*3600 {
		return domain.DispatchModelOutput{}, fmt.Errorf("eta response out of range: %.1f", payload.ETASeconds)
	}

	minutes := payload.ETAMinutes
	if minutes <= 0 {
		minutes = payload.ETASeconds / 60
	}
	if minutes <= 0 {
		return domain.DispatchModelOutput{}, fmt.Errorf("eta response non-positive: %.1fs", payload.ETASeconds)
	}
	return domain.DispatchModelOutput{
		// Score stays at the rule value: EvaluateWithPolicy recomposes it from
		// the served arrival leg with the current policy weights.
		Score:        0,
		Confidence:   "medium",
		Source:       firstNonEmpty(payload.DecisionSource, "model"),
		ModelVersion: payload.ModelVersion,
		ETAMinutes:   minutes,
	}, nil
}

func firstNonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
