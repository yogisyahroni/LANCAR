package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"tembus/payment-service/internal/featureflags"
	"time"

	"github.com/google/uuid"
)

type invoiceResponse struct {
	Token      string `json:"Token"`
	InvoiceURL string `json:"InvoiceURL"`
	Provider   string `json:"-"`
}

func createInvoiceViaGateway(ctx context.Context, orderID string, grossAmountIDR int64, userID uuid.UUID, flagReader featureflags.FlagReader) (invoiceResponse, error) {
	gatewayURL := os.Getenv("INTEGRATION_GATEWAY_URL")
	if gatewayURL == "" {
		gatewayURL = "http://integration-gateway:8085"
	}
	// The integration gateway authenticates internal calls with INTERNAL_API_KEY.
	// Older deployments only set INTERNAL_PAYMENT_API_KEY, so accept it as a
	// fallback instead of sending an empty header and receiving 401.
	internalAPIKey := strings.TrimSpace(os.Getenv("INTERNAL_API_KEY"))
	if internalAPIKey == "" {
		internalAPIKey = strings.TrimSpace(os.Getenv("INTERNAL_PAYMENT_API_KEY"))
	}

	payload := map[string]any{
		"reference_id":   orderID,
		"amount":         grossAmountIDR,
		"description":    "wallet_topup",
		"customer_name":  userID.String(),
		"customer_email": "",
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return invoiceResponse{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, gatewayURL+"/api/internal/payment/invoice", bytes.NewReader(body))
	if err != nil {
		return invoiceResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if internalAPIKey != "" {
		req.Header.Set("X-Internal-Api-Key", internalAPIKey)
	}

	// Explicit runtime provider wins. Feature flags remain a compatibility
	// fallback for deployments that still route only Midtrans/Xendit.
	provider := "midtrans"
	if configured := strings.ToLower(strings.TrimSpace(os.Getenv("ACTIVE_PAYMENT_PROVIDER"))); configured != "" {
		provider = configured
		req.Header.Set("X-Payment-Provider", configured)
	} else if flagReader != nil {
		flag, err := flagReader.GetFlag(ctx, "payment_provider_xendit")
		if err == nil && flag != nil && flag.IsEnabled {
			provider = "xendit"
			req.Header.Set("X-Payment-Provider", "xendit")
		} else {
			req.Header.Set("X-Payment-Provider", "midtrans")
		}
	} else {
		req.Header.Set("X-Payment-Provider", "midtrans")
	}

	if err := gatewayBreaker.Allow(); err != nil {
		return invoiceResponse{}, fmt.Errorf("payment gateway circuit open, invoice skipped: %w", err)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		recordGatewayOutcome(err)
		return invoiceResponse{}, fmt.Errorf("payment gateway request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		statusErr := fmt.Errorf("payment gateway rejected with status %d", resp.StatusCode)
		if resp.StatusCode >= 500 {
			recordGatewayOutcome(statusErr)
		} else {
			// 4xx adalah penolakan permintaan, bukan gateway sakit.
			recordGatewayOutcome(nil)
		}
		return invoiceResponse{}, statusErr
	}
	recordGatewayOutcome(nil)

	var result invoiceResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return invoiceResponse{}, fmt.Errorf("failed to parse gateway response: %w", err)
	}

	if result.Token == "" && result.InvoiceURL == "" {
		return invoiceResponse{}, errors.New("gateway response did not include token or invoice URL")
	}
	result.Provider = provider

	return result, nil
}
