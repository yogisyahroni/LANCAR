package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
)

// Berkas ini memuat pengiriman push notification SOS (FCM), dipisahkan dari
// sos_service.go supaya berkas alur insiden tetap di bawah batas baris repo.
// Pemanggilnya fire-and-forget: kegagalan push dicatat, tidak menggagalkan
// alur SOS.

// sendFCMPushNotification mengirim FCM data-only push notification ke satu device token
// melalui NOTIFICATION_PUSH_PROVIDER_URL (notification-service internal endpoint).
// Ini adalah fire-and-forget — dipanggil dari goroutine paralel.
func sendFCMPushNotification(deviceToken string, data map[string]string) error {
	pushURL := os.Getenv("NOTIFICATION_PUSH_PROVIDER_URL")
	if pushURL == "" {
		return fmt.Errorf("NOTIFICATION_PUSH_PROVIDER_URL tidak dikonfigurasi di environment")
	}

	payload := map[string]interface{}{
		"device_token": deviceToken,
		"data":         data,
		"priority":     "high",
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("gagal encode FCM payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, pushURL+"/internal/push", bytes.NewBuffer(body))
	if err != nil {
		return fmt.Errorf("gagal membuat HTTP request ke push provider: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	pushToken := os.Getenv("NOTIFICATION_PUSH_PROVIDER_TOKEN")
	if pushToken != "" {
		req.Header.Set("Authorization", "Bearer "+pushToken)
	}

	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("FCM provider HTTP error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("FCM provider menolak request, status: %d", resp.StatusCode)
	}
	return nil
}

func (s *DefaultSosService) sendFCMPushNotification(ctx context.Context, userIDs []uuid.UUID, pushType string, data map[string]string) {
	if data == nil {
		data = make(map[string]string)
	}
	data["type"] = pushType

	tokensMap, err := s.sosRepo.GetFCMTokensByUserIDs(ctx, userIDs)
	if err != nil {
		slog.ErrorContext(ctx, "failed to get FCM tokens for push notification", "error", err)
		return
	}

	for _, tokens := range tokensMap {
		for _, token := range tokens {
			go func(t string) {
				if err := sendFCMPushNotification(t, data); err != nil {
					// FCM registration tokens are credentials. Never put the token
					// itself into logs; the structured error remains actionable.
					slog.WarnContext(ctx, "failed to send FCM push notification", "error", err)
				}
			}(token)
		}
	}
}
