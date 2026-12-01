package provider

import (
	"bytes"
	"encoding/json"
	"strings"
)

const maxRetainedPayloadBytes = 64 << 10

var sensitiveKeys = []string{
	"card", "cvv", "cvc", "pan", "expiry", "expire", "token",
	"secret", "password", "signature", "authorization", "private_key",
	"account_number", "iban", "pin",
}

// SanitizePayload prepares a provider callback for durable retention. Card
// data, credentials, tokens and signatures are removed before the payload can
// reach payment_intent_events, and unparseable or oversized input is replaced
// with a marker instead of being stored raw.
func SanitizePayload(raw []byte) []byte {
	if len(raw) == 0 {
		return []byte(`{}`)
	}
	if len(raw) > maxRetainedPayloadBytes {
		return []byte(`{"redacted":"payload_too_large"}`)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return []byte(`{"redacted":"unparseable_provider_payload"}`)
	}
	sanitized, err := json.Marshal(redactValue(value, 0))
	if err != nil {
		return []byte(`{"redacted":"unparseable_provider_payload"}`)
	}
	return sanitized
}

func redactValue(value any, depth int) any {
	if depth > 8 {
		return "[REDACTED]"
	}
	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, item := range typed {
			if isSensitiveKey(key) {
				result[key] = "[REDACTED]"
				continue
			}
			result[key] = redactValue(item, depth+1)
		}
		return result
	case []any:
		result := make([]any, len(typed))
		for i, item := range typed {
			result[i] = redactValue(item, depth+1)
		}
		return result
	default:
		return value
	}
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, marker := range sensitiveKeys {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
