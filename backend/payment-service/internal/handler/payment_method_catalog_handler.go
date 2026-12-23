package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"tembus/payment-service/internal/domain"
)

// paymentMethodResponse is the wire shape of one catalog row. It stays separate
// from domain.PaymentMethodOption so the internal row (market code, enabled
// flag) never reaches the client.
type paymentMethodResponse struct {
	PaymentMethod  string         `json:"payment_method"`
	Provider       string         `json:"provider"`
	Currency       string         `json:"currency"`
	MinAmountMinor *int64         `json:"min_amount_minor,omitempty"`
	MaxAmountMinor *int64         `json:"max_amount_minor,omitempty"`
	RiskContext    map[string]any `json:"risk_context"`
	Version        int64          `json:"version"`
}

type PaymentMethodCatalogHandler struct{ db *sql.DB }

func NewPaymentMethodCatalogHandler(db *sql.DB) *PaymentMethodCatalogHandler {
	return &PaymentMethodCatalogHandler{db: db}
}

// List is the customer read contract for market- and value-eligible payment
// methods. Availability is remote data; the app must not infer a method from
// a country label or hardcoded currency assumption.
func (h *PaymentMethodCatalogHandler) List(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writePaymentIntentError(w, http.StatusMethodNotAllowed, "ERR_METHOD_NOT_ALLOWED")
		return
	}
	marketCode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("market_code")))
	currency := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("currency")))
	amount, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("amount_minor")), 10, 64)
	if marketCode == "" || len(currency) != 3 || amount <= 0 || err != nil {
		writePaymentIntentError(w, http.StatusBadRequest, "ERR_INVALID_PAYMENT_METHOD_CONTEXT")
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT market_code, currency, payment_method, provider, enabled,
		       min_amount_minor, max_amount_minor, risk_context, version
		  FROM payment_method_catalog
		 WHERE market_code = $1 AND currency = $2
		 ORDER BY payment_method, provider`, marketCode, currency)
	if err != nil {
		writePaymentIntentError(w, http.StatusServiceUnavailable, "ERR_PAYMENT_METHOD_CATALOG_UNAVAILABLE")
		return
	}
	defer func() { _ = rows.Close() }()
	catalog := make([]domain.PaymentMethodOption, 0)
	for rows.Next() {
		var item domain.PaymentMethodOption
		var risk []byte
		if err := rows.Scan(&item.MarketCode, &item.Currency, &item.PaymentMethod, &item.Provider, &item.Enabled, &item.MinAmountMinor, &item.MaxAmountMinor, &risk, &item.Version); err != nil {
			writePaymentIntentError(w, http.StatusServiceUnavailable, "ERR_PAYMENT_METHOD_CATALOG_UNAVAILABLE")
			return
		}
		item.RiskContext = map[string]any{}
		if len(risk) > 0 {
			if err := json.Unmarshal(risk, &item.RiskContext); err != nil {
				writePaymentIntentError(w, http.StatusServiceUnavailable, "ERR_PAYMENT_METHOD_CATALOG_UNAVAILABLE")
				return
			}
		}
		catalog = append(catalog, item)
	}
	if err := rows.Err(); err != nil {
		writePaymentIntentError(w, http.StatusServiceUnavailable, "ERR_PAYMENT_METHOD_CATALOG_UNAVAILABLE")
		return
	}
	// Eligibility lives in the domain filter, not in the SQL predicate, so the
	// same rule can be unit tested without a database.
	available := domain.FilterAvailablePaymentMethods(catalog, marketCode, currency, amount)
	methods := make([]paymentMethodResponse, 0, len(available))
	for _, item := range available {
		methods = append(methods, paymentMethodResponse{
			PaymentMethod:  item.PaymentMethod,
			Provider:       item.Provider,
			Currency:       item.Currency,
			MinAmountMinor: item.MinAmountMinor,
			MaxAmountMinor: item.MaxAmountMinor,
			RiskContext:    item.RiskContext,
			Version:        item.Version,
		})
	}
	w.Header().Set("Cache-Control", "private, max-age=60")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"data":    methods,
		"context": map[string]any{"market_code": marketCode, "currency": currency, "amount_minor": amount},
	})
}
