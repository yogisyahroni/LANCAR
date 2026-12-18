package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"strings"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/pkg/resilience"
	"time"
)

type mapsRepo struct {
	gatewayURL     string
	internalAPIKey string
	httpClient     *http.Client
}

// doMapsRequest menjalankan satu permintaan ke gateway dengan percobaan ulang
// pada kegagalan yang memang layak diulang.
//
// Kenapa request dibangun ulang tiap percobaan, bukan sekali lalu diulang:
// body permintaan adalah io.Reader sekali pakai. Mengulang request yang sama
// akan mengirim body kosong pada percobaan kedua dan menghasilkan 400 yang
// terlihat seperti kesalahan gateway, bukan kesalahan pemanggil.
//
// Apa yang diulang dan apa yang tidak: kegagalan transport dan 5xx diulang
// (gateway sedang tidak sehat); 4xx TIDAK diulang karena permintaan yang sama
// akan ditolak dengan cara yang sama, dan mengulangnya hanya membebani jalur
// yang sudah menolak. Operasi di sini adalah komputasi baca-saja — distance
// matrix dan optimasi rute tidak mengubah keadaan apa pun — sehingga mengulang
// tidak berisiko menggandakan efek samping.
func (r *mapsRepo) doMapsRequest(ctx context.Context, path string, payload any) (*http.Response, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("maps gateway request invalid: %w", err)
	}

	// Pembawa hasil percobaan terakhir. Sengaja variabel lokal, bukan field pada
	// mapsRepo: dua permintaan yang berjalan bersamaan akan saling menimpa field
	// itu, dan respon yang tertukar antara dua pemanggil adalah data race pada
	// kode yang justru sedang dibuat tahan lama.
	var (
		lastErr  error
		lastResp *http.Response
	)
	retryErr := resilience.WithRetry(ctx, resilience.DefaultRetryConfig(), func() (bool, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.gatewayURL+path, bytes.NewReader(body))
		if err != nil {
			// Permintaan yang tidak bisa dibangun tidak akan berhasil bila
			// diulang; hentikan segera.
			lastErr = fmt.Errorf("maps gateway request invalid: %w", err)
			return false, lastErr
		}
		req.Header.Set("Content-Type", "application/json")
		if r.internalAPIKey != "" {
			req.Header.Set("X-Internal-Api-Key", r.internalAPIKey)
		}

		resp, err := r.httpClient.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("maps gateway request failed: %w", err)
			return true, lastErr
		}
		if resp.StatusCode >= 500 {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("maps gateway api error: status %d", resp.StatusCode)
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

func NewMapsRepository(apiKey string) (domain.MapsRepository, error) {
	// apiKey is ignored because we hit the gateway, but we keep the signature
	// for backward compatibility with cmd/api/main.go.
	gatewayURL := strings.TrimRight(os.Getenv("INTEGRATION_GATEWAY_URL"), "/")
	if gatewayURL == "" {
		gatewayURL = "http://integration-gateway:8085"
	}
	internalAPIKey := os.Getenv("INTERNAL_API_KEY")

	timeout := 15 * time.Second

	return &mapsRepo{
		gatewayURL:     gatewayURL,
		internalAPIKey: internalAPIKey,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}, nil
}

type DistanceMatrixRequest struct {
	OriginLat  float64 `json:"origin_lat"`
	OriginLng  float64 `json:"origin_lng"`
	DestLat    float64 `json:"dest_lat"`
	DestLng    float64 `json:"dest_lng"`
	UseTraffic bool    `json:"use_traffic"`
}

type DistanceMatrixResponse struct {
	DistanceKM  float64 `json:"distance_km"`
	DurationMin float64 `json:"duration_min"`
	OriginAddr  string  `json:"origin_addr"`
	DestAddr    string  `json:"dest_addr"`
}

func (r *mapsRepo) GetDistanceMatrix(ctx context.Context, originLat, originLng, destLat, destLng float64, useTraffic bool) (float64, float64, string, string, error) {
	if err := validateCoordinate(originLat, originLng); err != nil {
		return 0, 0, "", "", fmt.Errorf("invalid origin coordinates: %w", err)
	}
	if err := validateCoordinate(destLat, destLng); err != nil {
		return 0, 0, "", "", fmt.Errorf("invalid destination coordinates: %w", err)
	}
	payload := DistanceMatrixRequest{
		OriginLat:  originLat,
		OriginLng:  originLng,
		DestLat:    destLat,
		DestLng:    destLng,
		UseTraffic: useTraffic,
	}

	resp, err := r.doMapsRequest(ctx, "/api/internal/maps/distance-matrix", payload)
	if err != nil {
		return 0, 0, "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, 0, "", "", fmt.Errorf("maps gateway api error: status %d", resp.StatusCode)
	}

	var result DistanceMatrixResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, 0, "", "", fmt.Errorf("maps gateway response invalid: %w", err)
	}
	if err := validateRouteMetrics(result.DistanceKM, result.DurationMin); err != nil {
		return 0, 0, "", "", fmt.Errorf("maps gateway response invalid: %w", err)
	}

	return result.DistanceKM, result.DurationMin, result.OriginAddr, result.DestAddr, nil
}

type OptimizeWaypointsRequest struct {
	Origin     domain.Waypoint   `json:"origin"`
	Waypoints  []domain.Waypoint `json:"waypoints"`
	Dest       domain.Waypoint   `json:"dest"`
	UseTraffic bool              `json:"use_traffic"`
}

func (r *mapsRepo) OptimizeWaypoints(ctx context.Context, origin domain.Waypoint, waypoints []domain.Waypoint, dest domain.Waypoint, useTraffic bool) (*domain.OptimizedRouteResult, error) {
	if err := validateCoordinate(origin.Lat, origin.Lng); err != nil {
		return nil, fmt.Errorf("invalid route origin: %w", err)
	}
	if err := validateCoordinate(dest.Lat, dest.Lng); err != nil {
		return nil, fmt.Errorf("invalid route destination: %w", err)
	}
	for i, waypoint := range waypoints {
		if err := validateCoordinate(waypoint.Lat, waypoint.Lng); err != nil {
			return nil, fmt.Errorf("invalid route waypoint %d: %w", i, err)
		}
	}
	payload := OptimizeWaypointsRequest{
		Origin:     origin,
		Waypoints:  waypoints,
		Dest:       dest,
		UseTraffic: useTraffic,
	}

	resp, err := r.doMapsRequest(ctx, "/api/internal/maps/optimize-waypoints", payload)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("maps gateway optimize api error: status %d", resp.StatusCode)
	}

	var result domain.OptimizedRouteResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("maps gateway optimize response invalid: %w", err)
	}
	if err := validateRouteMetrics(result.DistanceKM, result.DurationMin); err != nil {
		return nil, fmt.Errorf("maps gateway optimize response invalid: %w", err)
	}

	return &result, nil
}

func validateCoordinate(lat, lng float64) error {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lng) || math.IsInf(lng, 0) {
		return fmt.Errorf("coordinates must be finite")
	}
	if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		return fmt.Errorf("coordinates are outside valid bounds")
	}
	return nil
}

func validateRouteMetrics(distanceKM, durationMin float64) error {
	if math.IsNaN(distanceKM) || math.IsInf(distanceKM, 0) || distanceKM < 0 {
		return fmt.Errorf("distance must be finite and non-negative")
	}
	if math.IsNaN(durationMin) || math.IsInf(durationMin, 0) || durationMin < 0 {
		return fmt.Errorf("duration must be finite and non-negative")
	}
	return nil
}
