package domain

import "strings"

// PaymentMethodOption is one row of the payment method catalog. Availability is
// catalog data, never a hardcoded per-country branch in a handler.
type PaymentMethodOption struct {
	MarketCode     string
	Currency       string
	PaymentMethod  string
	Provider       string
	Enabled        bool
	MinAmountMinor *int64
	MaxAmountMinor *int64
	RiskContext    map[string]any
	Version        int64
}

// AvailableFor answers whether this catalog row may be shown for the request
// context. A method published for another market or currency never leaks into
// the response, and amount bounds are inclusive.
func (o PaymentMethodOption) AvailableFor(marketCode, currency string, amountMinor int64) bool {
	if !o.Enabled || o.MarketCode != marketCode || o.Currency != currency || amountMinor <= 0 {
		return false
	}
	if o.MinAmountMinor != nil && amountMinor < *o.MinAmountMinor {
		return false
	}
	if o.MaxAmountMinor != nil && amountMinor > *o.MaxAmountMinor {
		return false
	}
	return true
}

// FilterAvailablePaymentMethods keeps catalogue order and drops everything the
// market, currency or amount does not allow.
func FilterAvailablePaymentMethods(rows []PaymentMethodOption, marketCode, currency string, amountMinor int64) []PaymentMethodOption {
	marketCode = strings.ToLower(strings.TrimSpace(marketCode))
	currency = strings.ToUpper(strings.TrimSpace(currency))
	result := make([]PaymentMethodOption, 0, len(rows))
	for _, row := range rows {
		if row.AvailableFor(marketCode, currency, amountMinor) {
			result = append(result, row)
		}
	}
	return result
}
