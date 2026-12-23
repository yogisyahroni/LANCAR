package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

const providerResponseLimit = 1 << 20

// doJSON performs one provider HTTP call and decodes the JSON response. The
// client is always supplied by the caller so every adapter is testable against
// httptest without touching a sandbox account.
func doJSON(ctx context.Context, client *http.Client, method, url string, body any, headers map[string]string, out any) error {
	if client == nil {
		client = defaultProviderClient()
	}
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	payload, err := io.ReadAll(io.LimitReader(response.Body, providerResponseLimit))
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return ProviderHTTPError{StatusCode: response.StatusCode, Body: strings.TrimSpace(string(payload))}
	}
	if out == nil || len(payload) == 0 {
		return nil
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return err
	}
	return nil
}

// ProviderHTTPError keeps the provider status visible without leaking the raw
// request. Callers treat it as a provider-side failure, never as success.
type ProviderHTTPError struct {
	StatusCode int
	Body       string
}

func (e ProviderHTTPError) Error() string {
	return "provider responded " + http.StatusText(e.StatusCode)
}

func defaultProviderClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second}
}

func requireProviderConfig(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("payment provider " + field + " is required")
	}
	return nil
}

func basicAuth(user, password string) string {
	return base64.StdEncoding.EncodeToString([]byte(user + ":" + password))
}

func mustJSON(value any) []byte {
	encoded, err := json.Marshal(value)
	if err != nil {
		return []byte("{}")
	}
	return encoded
}

func newProviderRequestID() string {
	return uuid.NewString()
}
