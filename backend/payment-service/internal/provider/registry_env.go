package provider

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// NewEnvRegistry registers every provider whose credentials are present in the
// environment. A provider without credentials is not registered, so it can
// never be selected for a real payment or accept a webhook that it cannot
// verify.
func NewEnvRegistry() (*Registry, error) {
	var adapters []Adapter
	if key := strings.TrimSpace(os.Getenv("MIDTRANS_SERVER_KEY")); key != "" {
		adapter, err := NewMidtransAdapter(MidtransConfig{
			BaseURL:   firstEnv("MIDTRANS_BASE_URL", defaultBaseURL("midtrans")),
			ServerKey: key,
		})
		if err != nil {
			return nil, err
		}
		adapters = append(adapters, adapter)
	}
	if key := strings.TrimSpace(os.Getenv("XENDIT_SECRET_KEY")); key != "" {
		adapter, err := NewXenditAdapter(XenditConfig{
			BaseURL:       firstEnv("XENDIT_BASE_URL", defaultBaseURL("xendit")),
			APIKey:        key,
			CallbackToken: strings.TrimSpace(os.Getenv("XENDIT_CALLBACK_TOKEN")),
		})
		if err != nil {
			return nil, err
		}
		adapters = append(adapters, adapter)
	}
	if clientID := strings.TrimSpace(os.Getenv("DOKU_CLIENT_ID")); clientID != "" {
		secret := strings.TrimSpace(os.Getenv("DOKU_SECRET_KEY"))
		if secret == "" {
			return nil, fmt.Errorf("DOKU_SECRET_KEY is required when DOKU_CLIENT_ID is set")
		}
		adapter, err := NewDokuAdapter(DokuConfig{
			BaseURL:   firstEnv("DOKU_BASE_URL", defaultBaseURL("doku")),
			ClientID:  clientID,
			SecretKey: secret,
		})
		if err != nil {
			return nil, err
		}
		adapters = append(adapters, adapter)
	}
	// Setiap acquirer berjalan di belakang adapter yang sama: timeout per
	// percobaan, retry terbatas untuk lookup, dan circuit breaker bersama.
	// Create tetap satu percobaan karena timeout berarti hasilnya tidak pasti.
	for i, adapter := range adapters {
		adapters[i] = NewResilientAdapter(adapter, 10*time.Second, 2, 5, 30*time.Second)
	}
	if len(adapters) == 0 {
		return nil, fmt.Errorf("no payment provider credentials are configured")
	}
	return NewRegistry(adapters...), nil
}

func firstEnv(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func defaultBaseURL(providerName string) string {
	switch providerName {
	case "midtrans":
		return "https://api.sandbox.midtrans.com"
	case "xendit":
		return "https://api.xendit.co"
	case "doku":
		return "https://api-sandbox.doku.com"
	default:
		return ""
	}
}
