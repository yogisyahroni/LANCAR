package provider

import (
	"strings"

	"tembus/payment-service/internal/domain"
)

// CanonicalStatus translates a provider-specific raw status into the single
// vocabulary used by payment_intents. An unrecognized status becomes UNKNOWN so
// the intent is retained for reconciliation instead of being guessed as paid or
// failed. The boolean reports whether the raw status was recognized.
func CanonicalStatus(providerName, rawStatus string) (domain.PaymentIntentState, bool) {
	raw := strings.ToUpper(strings.TrimSpace(rawStatus))
	raw = strings.ReplaceAll(raw, "-", "_")
	raw = strings.ReplaceAll(raw, " ", "_")
	if raw == "" {
		return domain.PaymentIntentUnknown, false
	}
	switch strings.ToLower(strings.TrimSpace(providerName)) {
	case "midtrans":
		return midtransStatus(raw)
	case "xendit":
		return xenditStatus(raw)
	case "doku":
		return dokuStatus(raw)
	default:
		return domain.PaymentIntentUnknown, false
	}
}

func midtransStatus(raw string) (domain.PaymentIntentState, bool) {
	switch raw {
	case "AUTHORIZE":
		return domain.PaymentIntentAuthorized, true
	case "CAPTURE":
		return domain.PaymentIntentCaptured, true
	case "SETTLEMENT":
		return domain.PaymentIntentSettled, true
	case "PENDING":
		return domain.PaymentIntentProcessing, true
	case "DENY", "FAILURE":
		return domain.PaymentIntentFailed, true
	case "CANCEL":
		return domain.PaymentIntentCancelled, true
	case "EXPIRE":
		return domain.PaymentIntentExpired, true
	case "REFUND":
		return domain.PaymentIntentRefunded, true
	case "PARTIAL_REFUND":
		return domain.PaymentIntentPartiallyRefunded, true
	case "CHARGEBACK", "PARTIAL_CHARGEBACK":
		return domain.PaymentIntentChargeback, true
	default:
		return domain.PaymentIntentUnknown, false
	}
}

func xenditStatus(raw string) (domain.PaymentIntentState, bool) {
	switch raw {
	case "PENDING", "PROCESSING":
		return domain.PaymentIntentProcessing, true
	case "PAID":
		return domain.PaymentIntentPaid, true
	case "SETTLED", "COMPLETED":
		return domain.PaymentIntentSettled, true
	case "EXPIRED":
		return domain.PaymentIntentExpired, true
	case "FAILED":
		return domain.PaymentIntentFailed, true
	case "REFUNDED", "SUCCEEDED":
		return domain.PaymentIntentRefunded, true
	case "PARTIALLY_REFUNDED":
		return domain.PaymentIntentPartiallyRefunded, true
	case "CHARGEBACK":
		return domain.PaymentIntentChargeback, true
	default:
		return domain.PaymentIntentUnknown, false
	}
}

func dokuStatus(raw string) (domain.PaymentIntentState, bool) {
	switch raw {
	case "REDIRECT", "REQUIRES_ACTION":
		return domain.PaymentIntentRequiresAction, true
	case "PENDING", "PROCESSING":
		return domain.PaymentIntentProcessing, true
	case "SUCCESS", "PAID", "SETTLEMENT":
		return domain.PaymentIntentPaid, true
	case "SETTLED":
		return domain.PaymentIntentSettled, true
	case "FAILED", "FAILURE":
		return domain.PaymentIntentFailed, true
	case "CANCELLED", "CANCELED":
		return domain.PaymentIntentCancelled, true
	case "EXPIRED":
		return domain.PaymentIntentExpired, true
	case "REFUNDED":
		return domain.PaymentIntentRefunded, true
	case "PARTIALLY_REFUNDED":
		return domain.PaymentIntentPartiallyRefunded, true
	case "CHARGEBACK":
		return domain.PaymentIntentChargeback, true
	default:
		return domain.PaymentIntentUnknown, false
	}
}

// SupportedProviders lists the adapters this build can route to.
func SupportedProviders() []string {
	return []string{"doku", "midtrans", "xendit"}
}
