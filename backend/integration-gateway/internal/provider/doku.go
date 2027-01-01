package provider

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"tembus/integration-gateway/internal/domain"
	"time"
)

// DokuProvider is the integration-gateway adapter for DOKU sandbox/core APIs.
// It is deliberately configuration-driven; credentials are never logged.
type DokuProvider struct {
	baseURL, clientID, secret string
	env                       string
	notificationURL           string
	paymentMethods            []string
	client                    *http.Client
}

type dokuCheckoutResponse struct {
	Response struct {
		Payment struct {
			URL string `json:"url"`
		} `json:"payment"`
	} `json:"response"`
}

func NewDokuProvider() *DokuProvider {
	base := strings.TrimRight(os.Getenv("DOKU_BASE_URL"), "/")
	if base == "" {
		base = "https://api-sandbox.doku.com"
	}
	return &DokuProvider{
		baseURL:         base,
		clientID:        os.Getenv("DOKU_CLIENT_ID"),
		secret:          os.Getenv("DOKU_SECRET_KEY"),
		env:             strings.ToLower(strings.TrimSpace(os.Getenv("DOKU_ENV"))),
		notificationURL: strings.TrimSpace(os.Getenv("DOKU_NOTIFICATION_URL")),
		paymentMethods:  dokuPaymentMethods(),
		client:          &http.Client{Timeout: 15 * time.Second},
	}
}

// dokuPaymentMethods reads the comma separated channel list. An empty list
// leaves the choice to the DOKU Dashboard instead of narrowing it silently.
func dokuPaymentMethods() []string {
	raw := strings.TrimSpace(os.Getenv("DOKU_PAYMENT_METHODS"))
	if raw == "" {
		return nil
	}
	methods := make([]string, 0, 4)
	for _, part := range strings.Split(raw, ",") {
		if method := strings.ToUpper(strings.TrimSpace(part)); method != "" {
			methods = append(methods, method)
		}
	}
	return methods
}

func (d *DokuProvider) configured() error {
	if d.clientID == "" || d.secret == "" {
		return errors.New("DOKU_CLIENT_ID and DOKU_SECRET_KEY are required")
	}
	looksSandbox := strings.Contains(strings.ToLower(d.baseURL), "sandbox")
	env := d.env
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
			return errors.New("DOKU_BASE_URL points to sandbox while DOKU_ENV is production")
		}
		if sandboxID := strings.TrimSpace(os.Getenv("DOKU_SANDBOX_CLIENT_ID")); sandboxID != "" && sandboxID == d.clientID {
			return errors.New("DOKU_CLIENT_ID must not reuse the sandbox client id")
		}
		if sandboxSecret := strings.TrimSpace(os.Getenv("DOKU_SANDBOX_SECRET_KEY")); sandboxSecret != "" && sandboxSecret == d.secret {
			return errors.New("DOKU_SECRET_KEY must not reuse the sandbox secret")
		}
	case "sandbox":
		if !looksSandbox {
			return errors.New("DOKU_BASE_URL must use a sandbox host while DOKU_ENV is sandbox")
		}
	default:
		return errors.New("DOKU_ENV must be sandbox or production")
	}
	return nil
}

func (d *DokuProvider) CreateInvoice(ctx context.Context, req domain.InvoiceRequest) (*domain.InvoiceResponse, error) {
	if err := d.configured(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.ReferenceID) == "" {
		return nil, errors.New("DOKU requires invoice reference_id")
	}
	if req.Amount <= 0 {
		return nil, errors.New("DOKU requires a positive invoice amount")
	}
	payment := map[string]any{"payment_due_date": dokuDueDateMinutes()}
	if len(d.paymentMethods) > 0 {
		payment["payment_method_types"] = d.paymentMethods
	}
	payload := map[string]any{
		"order":   map[string]any{"invoice_number": req.ReferenceID, "amount": req.Amount},
		"payment": payment,
	}
	if d.notificationURL != "" {
		// The Dashboard notification page is not writable on every sandbox
		// account, so the per-request override is what actually delivers the
		// webhook for this integration.
		payload["additional_info"] = map[string]any{"override_notification_url": d.notificationURL}
	}
	var out dokuCheckoutResponse
	if err := d.call(ctx, http.MethodPost, "/checkout/v1/payment", payload, &out); err != nil {
		return nil, err
	}
	if strings.TrimSpace(out.Response.Payment.URL) == "" {
		return nil, errors.New("doku checkout response did not include response.payment.url")
	}
	return &domain.InvoiceResponse{InvoiceURL: out.Response.Payment.URL}, nil
}

func dokuDueDateMinutes() int {
	value := strings.TrimSpace(os.Getenv("DOKU_PAYMENT_DUE_MINUTES"))
	if value == "" {
		return 60
	}
	minutes, err := strconv.Atoi(value)
	if err != nil || minutes <= 0 {
		return 60
	}
	return minutes
}

func (d *DokuProvider) CreateDisbursement(context.Context, domain.DisbursementRequest) (*domain.DisbursementResponse, error) {
	return nil, errors.New("DOKU disbursement is not implemented in integration-gateway")
}
func (d *DokuProvider) QueryDisbursement(context.Context, string) (*domain.DisbursementResponse, error) {
	return nil, errors.New("DOKU disbursement lookup is not implemented in integration-gateway")
}

func (d *DokuProvider) call(ctx context.Context, method, path string, payload any, out any) error {
	body, _ := json.Marshal(payload)
	requestID := fmt.Sprintf("%d", time.Now().UnixNano())
	timestamp := time.Now().UTC().Format(time.RFC3339)
	digest := sha256.Sum256(body)
	component := "Client-Id:" + d.clientID + "\n" +
		"Request-Id:" + requestID + "\n" +
		"Request-Timestamp:" + timestamp + "\n" +
		"Request-Target:" + path + "\n" +
		"Digest:" + base64.StdEncoding.EncodeToString(digest[:])
	mac := hmac.New(sha256.New, []byte(d.secret))
	_, _ = mac.Write([]byte(component))
	req, err := http.NewRequestWithContext(ctx, method, d.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Client-Id", d.clientID)
	req.Header.Set("Request-Id", requestID)
	req.Header.Set("Request-Timestamp", timestamp)
	req.Header.Set("Signature", "HMACSHA256="+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	resp, err := d.client.Do(req)
	if err != nil {
		return fmt.Errorf("doku request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		// DOKU error bodies are useful for sandbox contract debugging, but do not
		// include request credentials or signed headers in this message.
		return fmt.Errorf("doku rejected request with status %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
