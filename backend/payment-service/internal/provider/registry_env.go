package provider

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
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
		config, err := dokuConfigFromEnv(clientID, secret)
		if err != nil {
			return nil, err
		}
		adapter, err := NewDokuAdapter(config)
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

// dokuConfigFromEnv keeps sandbox and production DOKU deployments apart. The
// declared DOKU_ENV must agree with DOKU_BASE_URL, production must not reuse a
// sandbox key, and the notification Request-Target is derived from the
// configured notification URL because the gateway rewrites the public path.
func dokuConfigFromEnv(clientID, secret string) (DokuConfig, error) {
	baseURL := strings.TrimRight(firstEnv("DOKU_BASE_URL", defaultBaseURL("doku")), "/")
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return DokuConfig{}, fmt.Errorf("DOKU_BASE_URL must be a valid absolute URL")
	}
	host := strings.ToLower(parsed.Hostname())
	looksSandbox := strings.Contains(host, "sandbox")
	env := strings.ToLower(strings.TrimSpace(os.Getenv("DOKU_ENV")))
	if env == "" {
		if looksSandbox {
			env = "sandbox"
		} else {
			env = "production"
		}
	}
	switch env {
	case "production":
		if looksSandbox {
			return DokuConfig{}, fmt.Errorf("DOKU_BASE_URL points to sandbox while DOKU_ENV is production")
		}
		if sandboxClient := strings.TrimSpace(os.Getenv("DOKU_SANDBOX_CLIENT_ID")); sandboxClient != "" && sandboxClient == clientID {
			return DokuConfig{}, fmt.Errorf("DOKU_CLIENT_ID reuses the sandbox client id in production")
		}
		if sandboxSecret := strings.TrimSpace(os.Getenv("DOKU_SANDBOX_SECRET_KEY")); sandboxSecret != "" && sandboxSecret == secret {
			return DokuConfig{}, fmt.Errorf("DOKU_SECRET_KEY reuses the sandbox secret in production")
		}
	case "sandbox":
		if !looksSandbox {
			return DokuConfig{}, fmt.Errorf("DOKU_BASE_URL must use a sandbox host while DOKU_ENV is sandbox")
		}
	default:
		return DokuConfig{}, fmt.Errorf("DOKU_ENV must be sandbox or production")
	}
	requestTarget := strings.TrimSpace(os.Getenv("DOKU_REQUEST_TARGET"))
	if requestTarget == "" {
		notificationURL := strings.TrimSpace(os.Getenv("DOKU_NOTIFICATION_URL"))
		if notificationURL != "" {
			parsedNotification, err := url.Parse(notificationURL)
			if err != nil || parsedNotification.Path == "" || parsedNotification.Path == "/" {
				return DokuConfig{}, fmt.Errorf("DOKU_NOTIFICATION_URL must include the notification path")
			}
			requestTarget = parsedNotification.Path
		}
	}
	if requestTarget == "" {
		return DokuConfig{}, fmt.Errorf("DOKU_NOTIFICATION_URL or DOKU_REQUEST_TARGET is required when DOKU_CLIENT_ID is set")
	}
	if !strings.HasPrefix(requestTarget, "/") {
		return DokuConfig{}, fmt.Errorf("DOKU_REQUEST_TARGET must start with /")
	}
	var replayWindow time.Duration
	if raw := strings.TrimSpace(os.Getenv("DOKU_WEBHOOK_REPLAY_WINDOW_SECONDS")); raw != "" {
		seconds, err := strconv.Atoi(raw)
		if err != nil || seconds <= 0 {
			return DokuConfig{}, fmt.Errorf("DOKU_WEBHOOK_REPLAY_WINDOW_SECONDS must be a positive integer")
		}
		replayWindow = time.Duration(seconds) * time.Second
	}
	return DokuConfig{
		BaseURL:       baseURL,
		ClientID:      clientID,
		SecretKey:     secret,
		RequestTarget: requestTarget,
		ReplayWindow:  replayWindow,
	}, nil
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
