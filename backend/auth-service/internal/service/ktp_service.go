package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrKTPDocumentMissing means the courier never uploaded a KTP document, so
// there is no verified record to attach the provider outcome to.
var ErrKTPDocumentMissing = errors.New("ktp document must be uploaded before verification")

// Provider failures are classified so the handler can answer 503 (quota) or
// 422 (image quality) instead of a generic 500. The provider message is never
// echoed because it can contain submitted identity data.
var (
	ErrKTPInsufficientQuota = errors.New("ktp provider quota exhausted")
	ErrKTPImageQuality      = errors.New("ktp image rejected by provider quality check")
)

// KTPVerificationResult carries the provider verdict. NIK, Name and BirthDate
// stay in memory only: they are used for masked audit logging and never
// persisted or returned to the client.
type KTPVerificationResult struct {
	Verified  bool   `json:"verified"`
	Provider  string `json:"provider"`
	Reason    string `json:"reason,omitempty"`
	NIK       string `json:"-"`
	Name      string `json:"-"`
	BirthDate string `json:"-"`
	// ReviewRequired means the attempt budget is spent and an admin must
	// decide manually. No vendor call is made for that attempt.
	ReviewRequired bool `json:"review_required,omitempty"`
}

type KTPVerificationService interface {
	VerifyKTP(ctx context.Context, imageBase64 string) (*KTPVerificationResult, error)
}

type mockKTPVerificationService struct{}

// NewKTPVerificationService mirrors NewLivenessService: local/UAT driver with
// no provider account required.
func NewKTPVerificationService() KTPVerificationService {
	return &mockKTPVerificationService{}
}

func (s *mockKTPVerificationService) VerifyKTP(ctx context.Context, imageBase64 string) (*KTPVerificationResult, error) {
	if imageBase64 == "" {
		return nil, errors.New("empty KTP image data")
	}

	select {
	case <-time.After(500 * time.Millisecond):
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// Sample NIK from the Verihubs documentation, never a real person's data.
	result := &KTPVerificationResult{
		Provider:  "mock",
		NIK:       "3173060510760011",
		Name:      "MOCK COURIER",
		BirthDate: "05-10-1976",
	}

	num, err := rand.Int(rand.Reader, big.NewInt(100))
	if err != nil {
		result.Verified = true
		return result, nil
	}

	result.Verified = num.Int64() >= 10
	if !result.Verified {
		result.Reason = "mock_rejected"
	}
	return result, nil
}

// VerihubsKTP runs OCR extraction followed by the Dukcapil identity match.
// Both calls must succeed before the KTP document is marked verified.
type VerihubsKTP struct {
	appID      string
	apiKey     string
	extractURL string
	verifyURL  string
	httpClient *http.Client
}

func NewVerihubsKTP(appID, apiKey string) *VerihubsKTP {
	return &VerihubsKTP{
		appID:      appID,
		apiKey:     apiKey,
		extractURL: envOrDefault("VERIHUBS_KTP_EXTRACT_URL", "https://api.verihubs.com/v2/ktp/extract"),
		verifyURL:  envOrDefault("VERIHUBS_KTP_VERIFY_URL", "https://api.verihubs.com/data-verification/id-verification/verify"),
		httpClient: &http.Client{
			// Two sequential provider calls, OCR then Dukcapil.
			Timeout: 20 * time.Second,
		},
	}
}

type verihubsKTPExtractRequest struct {
	Image           string `json:"image"`
	ValidateQuality bool   `json:"validate_quality"`
}

type verihubsKTPExtractResponse struct {
	Data struct {
		NIK         string `json:"nik"`
		FullName    string `json:"full_name"`
		DateOfBirth string `json:"date_of_birth"`
	} `json:"data"`
	Message   string `json:"message"`
	ErrorCode string `json:"error_code"`
}

type verihubsIDVRequest struct {
	NIK         string `json:"nik"`
	Name        string `json:"name"`
	BirthDate   string `json:"birth_date"`
	ReferenceID string `json:"reference_id"`
}

type verihubsIDVResponse struct {
	Data struct {
		NIK       bool `json:"nik"`
		Name      bool `json:"name"`
		BirthDate bool `json:"birth_date"`
	} `json:"data"`
	Message   string `json:"message"`
	ErrorCode string `json:"error_code"`
}

func (s *VerihubsKTP) VerifyKTP(ctx context.Context, imageBase64 string) (*KTPVerificationResult, error) {
	if s.appID == "" || s.apiKey == "" {
		return nil, errors.New("verihubs credentials not configured")
	}
	if strings.TrimSpace(imageBase64) == "" {
		return nil, errors.New("empty KTP image data")
	}
	for _, u := range []string{s.extractURL, s.verifyURL} {
		if !strings.HasPrefix(u, "https://") {
			return nil, fmt.Errorf("insecure or invalid KTP API URL: %s", u)
		}
	}

	var extracted verihubsKTPExtractResponse
	if err := s.postJSON(ctx, s.extractURL, verihubsKTPExtractRequest{Image: imageBase64, ValidateQuality: true}, &extracted); err != nil {
		return nil, err
	}
	// Verihubs answers some quality rejections with HTTP 200 plus an error_code.
	if err := ktpProviderError(extracted.ErrorCode); err != nil {
		return nil, err
	}
	if extracted.Data.NIK == "" || extracted.Data.FullName == "" || extracted.Data.DateOfBirth == "" {
		return &KTPVerificationResult{Provider: "verihubs", Reason: "ktp_not_extracted"}, nil
	}

	var matched verihubsIDVResponse
	payload := verihubsIDVRequest{
		NIK:         extracted.Data.NIK,
		Name:        extracted.Data.FullName,
		BirthDate:   extracted.Data.DateOfBirth,
		ReferenceID: uuid.NewString(),
	}
	if err := s.postJSON(ctx, s.verifyURL, payload, &matched); err != nil {
		return nil, err
	}
	if err := ktpProviderError(matched.ErrorCode); err != nil {
		return nil, err
	}

	result := &KTPVerificationResult{
		Provider:  "verihubs",
		NIK:       extracted.Data.NIK,
		Name:      extracted.Data.FullName,
		BirthDate: extracted.Data.DateOfBirth,
		Verified:  matched.Data.NIK && matched.Data.Name && matched.Data.BirthDate,
	}
	if !result.Verified {
		result.Reason = "dukcapil_mismatch"
	}
	return result, nil
}

func (s *VerihubsKTP) postJSON(ctx context.Context, url string, payload, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("App-ID", s.appID)
	req.Header.Set("API-Key", s.apiKey)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		// Provider error codes are safe to surface; the body may echo the
		// submitted identity data, so only the code is read.
		var providerErr struct {
			ErrorCode string `json:"error_code"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&providerErr)
		if classified := ktpProviderError(providerErr.ErrorCode); classified != nil {
			return classified
		}
		if providerErr.ErrorCode != "" {
			return fmt.Errorf("verihubs KTP API status %d: %s", resp.StatusCode, providerErr.ErrorCode)
		}
		return fmt.Errorf("verihubs KTP API returned status %d", resp.StatusCode)
	}

	return json.NewDecoder(resp.Body).Decode(out)
}

// ktpProviderError maps documented Verihubs error codes to the sentinels the
// handler understands. Unknown codes return nil so the caller keeps its own
// generic error path.
func ktpProviderError(code string) error {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "":
		return nil
	case "INSUFFICIENT_QUOTA":
		return fmt.Errorf("%w: %s", ErrKTPInsufficientQuota, code)
	case "KTP_NOT_DETECTED", "INVALID_PAYLOAD_IMAGE_FORMAT", "FAIL_ON_1", "FAIL_ON_2", "FAIL_ON_3", "LOW_QUALITY":
		return fmt.Errorf("%w: %s", ErrKTPImageQuality, code)
	}
	return nil
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// maskNIK keeps the first four and last four digits so an audit trail stays
// traceable without storing the full national identity number.
func maskNIK(nik string) string {
	nik = strings.TrimSpace(nik)
	if len(nik) <= 8 {
		return strings.Repeat("*", len(nik))
	}
	return nik[:4] + strings.Repeat("*", len(nik)-8) + nik[len(nik)-4:]
}
