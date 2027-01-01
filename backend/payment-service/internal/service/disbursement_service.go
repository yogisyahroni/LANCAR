package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"tembus/payment-service/internal/featureflags"
	"time"
)

type DisbursementService struct {
	gatewayUrl     string
	internalAPIKey string
	httpClient     *http.Client
	flagReader     featureflags.FlagReader
}

func NewDisbursementService(flagReader featureflags.FlagReader) *DisbursementService {
	gatewayUrl := os.Getenv("INTEGRATION_GATEWAY_URL")
	if gatewayUrl == "" {
		gatewayUrl = "http://integration-gateway:8085"
	}

	return &DisbursementService{
		gatewayUrl:     gatewayUrl,
		internalAPIKey: os.Getenv("INTERNAL_API_KEY"),
		httpClient:     &http.Client{Timeout: 15 * time.Second},
		flagReader:     flagReader,
	}
}

const (
	PayoutStatusCompleted = "completed"
	PayoutStatusPending   = "pending"
)

type disbursementRequest struct {
	ReferenceID        string `json:"ReferenceID"`
	Amount             int64  `json:"Amount"`
	BeneficiaryName    string `json:"BeneficiaryName"`
	BeneficiaryAccount string `json:"BeneficiaryAccount"`
	BeneficiaryBank    string `json:"BeneficiaryBank"`
	Notes              string `json:"Notes"`

	BeneficiaryPhone     string `json:"BeneficiaryPhone,omitempty"`
	BeneficiaryFirstName string `json:"BeneficiaryFirstName,omitempty"`
	BeneficiaryLastName  string `json:"BeneficiaryLastName,omitempty"`
	CustomerNumber       string `json:"CustomerNumber,omitempty"`
	ChannelCode          string `json:"ChannelCode,omitempty"`
	SenderFirstName      string `json:"SenderFirstName,omitempty"`
	SenderLastName       string `json:"SenderLastName,omitempty"`
	SenderPersonalID     string `json:"SenderPersonalID,omitempty"`
	SenderPersonalIDType string `json:"SenderPersonalIDType,omitempty"`
	SenderCountryCode    string `json:"SenderCountryCode,omitempty"`
	Currency             string `json:"Currency,omitempty"`
}

func bankDetailString(bankDetails map[string]any, key string) string {
	if value, ok := bankDetails[key]; ok && value != nil {
		return fmt.Sprintf("%v", value)
	}
	return ""
}

// CreatePayout returns "completed" or "pending". A pending transfer was
// accepted by the provider but not settled; callers must not mark it paid or
// refund it until reconciliation resolves it.
func (s *DisbursementService) CreatePayout(ctx context.Context, referenceID string, amount int64, bankDetails map[string]any) (string, error) {
	// Prepare payload for integration-gateway
	payload := disbursementRequest{
		ReferenceID:          referenceID,
		Amount:               amount,
		BeneficiaryName:      fmt.Sprintf("%v", bankDetails["account_holder"]),
		BeneficiaryAccount:   fmt.Sprintf("%v", bankDetails["account_number"]),
		BeneficiaryBank:      fmt.Sprintf("%v", bankDetails["bank_name"]),
		Notes:                fmt.Sprintf("Withdrawal %s", referenceID),
		BeneficiaryPhone:     bankDetailString(bankDetails, "beneficiary_phone"),
		BeneficiaryFirstName: bankDetailString(bankDetails, "beneficiary_first_name"),
		BeneficiaryLastName:  bankDetailString(bankDetails, "beneficiary_last_name"),
		CustomerNumber:       bankDetailString(bankDetails, "customer_number"),
		ChannelCode:          bankDetailString(bankDetails, "channel_code"),
		SenderFirstName:      bankDetailString(bankDetails, "sender_first_name"),
		SenderLastName:       bankDetailString(bankDetails, "sender_last_name"),
		SenderPersonalID:     bankDetailString(bankDetails, "sender_personal_id"),
		SenderPersonalIDType: bankDetailString(bankDetails, "sender_personal_id_type"),
		SenderCountryCode:    bankDetailString(bankDetails, "sender_country_code"),
		Currency:             bankDetailString(bankDetails, "currency"),
	}

	jsonBody, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.gatewayUrl+"/api/internal/payment/disburse", bytes.NewReader(jsonBody))
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", "application/json")
	if s.internalAPIKey != "" {
		req.Header.Set("X-Internal-Api-Key", s.internalAPIKey)
	}
	providerName := s.providerName(ctx)
	req.Header.Set("X-Payment-Provider", providerName)

	if err := gatewayBreaker.Allow(); err != nil {
		return "", fmt.Errorf("payment gateway circuit open, payout skipped: %w", err)
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		recordGatewayOutcome(err)
		return "", fmt.Errorf("payment gateway request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		var errResp map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&errResp)
		statusErr := fmt.Errorf("payment gateway error: %v", errResp)
		if resp.StatusCode >= 500 {
			recordGatewayOutcome(statusErr)
		} else {
			recordGatewayOutcome(nil)
		}
		return "", statusErr
	}
	recordGatewayOutcome(nil)

	var out struct {
		Status string `json:"status"`
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		// 2xx headers arrived but the body was cut off: the payout was
		// accepted and its outcome is ambiguous. Pending is the only safe
		// answer; completed would hide a potential failure.
		return PayoutStatusPending, nil
	}
	if len(body) > 0 {
		_ = json.Unmarshal(body, &out)
	}
	status := strings.TrimSpace(out.Status)
	if providerName == "doku" {
		// DOKU must state completed explicitly. Anything else on 2xx is
		// ambiguous and stays pending for reconciliation.
		if strings.EqualFold(status, PayoutStatusCompleted) {
			return PayoutStatusCompleted, nil
		}
		return PayoutStatusPending, nil
	}
	if strings.EqualFold(status, PayoutStatusPending) {
		return PayoutStatusPending, nil
	}
	return PayoutStatusCompleted, nil
}

func (s *DisbursementService) providerName(ctx context.Context) string {
	if s.flagReader != nil {
		flag, err := s.flagReader.GetFlag(ctx, "payment_provider_xendit")
		if err == nil && flag != nil && flag.IsEnabled {
			return "xendit"
		}
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("ACTIVE_PAYMENT_PROVIDER")), "doku") {
		return "doku"
	}
	return "midtrans"
}
