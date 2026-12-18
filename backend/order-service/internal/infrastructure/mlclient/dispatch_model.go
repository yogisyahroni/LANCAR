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
	"tembus/order-service/internal/pkg/resilience"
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
	resp, err := m.doETAPredict(ctx, body)
	if err != nil {
		return domain.DispatchModelOutput{}, err
	}
	defer resp.Body.Close()
	// Dikembalikan seperti semula: respons non-200 bukan payload yang bisa
	// didekode. Tanpa pemeriksaan ini, 400 dari ml-service akan masuk ke decoder
	// dan muncul sebagai "decode eta response", menyesatkan siapa pun yang
	// membaca log ke arah masalah serialisasi alih-alih penolakan permintaan.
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

// doETAPredict menjalankan satu panggilan prediksi dengan percobaan ulang.
//
// Kenapa request dibangun ulang tiap percobaan: body adalah io.Reader sekali
// pakai, sehingga mengulang request yang sama akan mengirim body kosong pada
// percobaan kedua dan menghasilkan 400 yang terbaca seperti kesalahan ml-service.
//
// Kenapa retry aman di sini: prediksi ETA adalah komputasi murni jarak -> menit.
// Tidak ada keadaan yang berubah di sisi mana pun, jadi percobaan ulang tidak
// bisa menggandakan efek. Ini berbeda tegas dari klien yang memindahkan uang
// (disburse, hold-deduct, sos-penalty): di sana retry tanpa idempotensi justru
// menciptakan pembayaran ganda, dan yang lebih buruk adalah gangguan jaringan
// yang hendak diperbaiki.
//
// 5xx dan kegagalan transport diulang; 4xx tidak, karena permintaan yang sama
// akan ditolak dengan cara yang sama.
func (m *ETADispatchModel) doETAPredict(ctx context.Context, body []byte) (*http.Response, error) {
	var (
		lastErr  error
		lastResp *http.Response
	)
	retryErr := resilience.WithRetry(ctx, resilience.DefaultRetryConfig(), func() (bool, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.baseURL+"/predict/eta", bytes.NewReader(body))
		if err != nil {
			lastErr = fmt.Errorf("build eta request: %w", err)
			return false, lastErr
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-Api-Key", os.Getenv("INTERNAL_API_KEY"))

		resp, err := m.client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("eta call failed: %w", err)
			return true, lastErr
		}
		if resp.StatusCode >= 500 {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("eta call status %d", resp.StatusCode)
			return true, lastErr
		}
		lastErr = nil
		lastResp = resp
		return false, nil
	})
	if retryErr != nil {
		return nil, lastErr
	}
	return lastResp, nil
}

func firstNonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
