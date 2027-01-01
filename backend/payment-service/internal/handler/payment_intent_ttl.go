package handler

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// defaultPaymentIntentTTLSeconds is a fallback only and preserves the previous
// 30 minute window. UNVERIFIED business policy: set PAYMENT_INTENT_TTL_SECONDS
// per market instead of relying on this value.
const defaultPaymentIntentTTLSeconds = 1800

// Structural safety cap, not a business policy: values above 24 hours are most
// likely a unit mistake (for example milliseconds entered as seconds).
const maxPaymentIntentTTLSeconds = 86400

func paymentIntentTTL() time.Duration {
	raw := strings.TrimSpace(os.Getenv("PAYMENT_INTENT_TTL_SECONDS"))
	if raw == "" {
		return defaultPaymentIntentTTLSeconds * time.Second
	}
	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds <= 0 || seconds > maxPaymentIntentTTLSeconds {
		return defaultPaymentIntentTTLSeconds * time.Second
	}
	return time.Duration(seconds) * time.Second
}
