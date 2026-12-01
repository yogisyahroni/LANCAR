package provider

import (
	"encoding/json"
	"fmt"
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
			InvoiceNumber string `json:"invoice_number"`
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
		return Notification{
			Reference:       body.Order.InvoiceNumber,
			ExternalID:      body.Order.InvoiceNumber,
			RawStatus:       body.Transaction.Status,
			ProviderEventID: body.Transaction.OriginalRequestID,
		}, nil
	default:
		return Notification{}, fmt.Errorf("unsupported provider %q", providerName)
	}
}
