package provider

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Notification is the subset of a provider callback the orchestration boundary
// needs. Reference is the same provider-side identifier stored in
// payment_intents.provider_reference when the intent was created, so a callback
// can be matched without guessing at provider-specific field names.
type Notification struct {
	Reference       string
	ExternalID      string
	RawStatus       string
	ProviderEventID string
	// Amount and Currency come from the signed provider payload when present.
	// They are validated against the stored transaction, never trusted alone.
	Amount   int64
	Currency string
}

// parseNotificationAmount accepts the documented IDR integer or a numeric
// string; decimals are rejected rather than rounded.
func parseNotificationAmount(raw json.RawMessage) (int64, error) {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" {
		return 0, nil
	}
	if strings.HasPrefix(text, `"`) {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return 0, err
		}
		text = strings.TrimSpace(s)
		if text == "" {
			return 0, nil
		}
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("amount %q is not a whole non-negative IDR value", text)
	}
	return value, nil
}

// ParseNotification reads the documented callback shape of each provider. An
// unknown shape is an error, never a silent guess at the status.
func ParseNotification(providerName string, payload []byte) (Notification, error) {
	var body struct {
		OrderID           string `json:"order_id"`
		ExternalID        string `json:"external_id"`
		Status            string `json:"status"`
		TransactionStatus string `json:"transaction_status"`
		TransactionID     string `json:"transaction_id"`
		ID                string `json:"id"`
		Order             struct {
			InvoiceNumber string          `json:"invoice_number"`
			Amount        json.RawMessage `json:"amount"`
			Currency      string          `json:"currency"`
		} `json:"order"`
		Transaction struct {
			Status            string `json:"status"`
			OriginalRequestID string `json:"original_request_id"`
		} `json:"transaction"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return Notification{}, fmt.Errorf("decode provider notification: %w", err)
	}
	switch strings.ToLower(strings.TrimSpace(providerName)) {
	case "midtrans":
		return Notification{
			Reference:       body.OrderID,
			ExternalID:      body.OrderID,
			RawStatus:       body.TransactionStatus,
			ProviderEventID: body.TransactionID,
		}, nil
	case "xendit":
		return Notification{
			Reference:  body.ID,
			ExternalID: body.ExternalID,
			RawStatus:  body.Status,
		}, nil
	case "doku":
		amount, err := parseNotificationAmount(body.Order.Amount)
		if err != nil {
			return Notification{}, fmt.Errorf("decode doku notification amount: %w", err)
		}
		return Notification{
			Reference:       body.Order.InvoiceNumber,
			ExternalID:      body.Order.InvoiceNumber,
			RawStatus:       body.Transaction.Status,
			ProviderEventID: body.Transaction.OriginalRequestID,
			Amount:          amount,
			Currency:        strings.ToUpper(strings.TrimSpace(body.Order.Currency)),
		}, nil
	default:
		return Notification{}, fmt.Errorf("unsupported provider %q", providerName)
	}
}
