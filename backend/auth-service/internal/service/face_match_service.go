package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// FaceMatchThreshold is the minimum similarity for a selfie to be accepted
// against the KTP portrait. Same value as the liveness gate.
const FaceMatchThreshold = 0.8

// FaceMatchResult is the verdict kept for the admin review queue. The images
// themselves are never persisted, only the verdict and the score.
type FaceMatchResult struct {
	Matched  bool    `json:"matched"`
	Score    float64 `json:"score"`
	Provider string  `json:"provider"`
	Reason   string  `json:"reason,omitempty"`
}

type FaceMatchService interface {
	// Match compares the registration selfie against the KTP portrait. Both
	// images arrive in the same request because no image copy is stored.
	Match(ctx context.Context, ktpImageBase64, selfieBase64 string) (*FaceMatchResult, error)
}

type mockFaceMatchService struct{}

func NewFaceMatchService() FaceMatchService {
	return &mockFaceMatchService{}
}

// Match is deterministic so tests and UAT get a stable verdict: an empty
// selfie or a selfie containing "mismatch" is rejected, everything else scores
// above the threshold.
func (s *mockFaceMatchService) Match(ctx context.Context, ktpImageBase64, selfieBase64 string) (*FaceMatchResult, error) {
	if strings.TrimSpace(ktpImageBase64) == "" {
		return nil, errors.New("empty KTP image data")
	}
	if strings.TrimSpace(selfieBase64) == "" {
		return nil, errors.New("empty selfie image data")
	}

	select {
	case <-time.After(500 * time.Millisecond):
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	result := &FaceMatchResult{Provider: "mock", Matched: true, Score: 0.95}
	if strings.Contains(strings.ToLower(selfieBase64), "mismatch") {
		result.Matched = false
		result.Score = 0.2
		result.Reason = "face_mismatch"
	}
	return result, nil
}

// VerihubsFaceMatch posts both images to the face comparison endpoint.
//
// UNVERIFIED: Verihubs does not document a face-compare endpoint yet, so the
// URL and the response shape are a local assumption. Keep them behind
// VERIHUBS_FACE_MATCH_URL and fail closed until the provider contract is
// confirmed.
type VerihubsFaceMatch struct {
	appID      string
	apiKey     string
	matchURL   string
	httpClient *http.Client
}

func NewVerihubsFaceMatch(appID, apiKey string) *VerihubsFaceMatch {
	return &VerihubsFaceMatch{
		appID:    appID,
		apiKey:   apiKey,
		matchURL: envOrDefault("VERIHUBS_FACE_MATCH_URL", "https://api.verihubs.com/v1/face/match"),
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

type verihubsFaceMatchRequest struct {
	ImageKTP    string `json:"image_ktp"`
	ImageSelfie string `json:"image_selfie"`
}

type verihubsFaceMatchResponse struct {
	Data struct {
		Matched bool    `json:"matched"`
		Score   float64 `json:"score"`
	} `json:"data"`
	Message   string `json:"message"`
	ErrorCode string `json:"error_code"`
}

func (s *VerihubsFaceMatch) Match(ctx context.Context, ktpImageBase64, selfieBase64 string) (*FaceMatchResult, error) {
	if s.appID == "" || s.apiKey == "" {
		return nil, errors.New("verihubs credentials not configured")
	}
	if strings.TrimSpace(ktpImageBase64) == "" {
		return nil, errors.New("empty KTP image data")
	}
	if strings.TrimSpace(selfieBase64) == "" {
		return nil, errors.New("empty selfie image data")
	}
	if !strings.HasPrefix(s.matchURL, "https://") {
		return nil, fmt.Errorf("insecure or invalid face match API URL: %s", s.matchURL)
	}

	body, err := json.Marshal(verihubsFaceMatchRequest{ImageKTP: ktpImageBase64, ImageSelfie: selfieBase64})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.matchURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("App-ID", s.appID)
	req.Header.Set("API-Key", s.apiKey)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		var providerErr struct {
			ErrorCode string `json:"error_code"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&providerErr)
		if providerErr.ErrorCode != "" {
			return nil, fmt.Errorf("verihubs face match status %d: %s", resp.StatusCode, providerErr.ErrorCode)
		}
		return nil, fmt.Errorf("verihubs face match returned status %d", resp.StatusCode)
	}

	var out verihubsFaceMatchResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}

	result := &FaceMatchResult{
		Provider: "verihubs",
		Score:    out.Data.Score,
		Matched:  out.Data.Matched && out.Data.Score >= FaceMatchThreshold,
	}
	if !result.Matched {
		result.Reason = "face_mismatch"
	}
	return result, nil
}
