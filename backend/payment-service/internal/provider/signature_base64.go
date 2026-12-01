package provider

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// VerifyHMACSHA256Base64 is the base64 variant used by Doku-style callbacks.
// Inputs fail closed and the comparison is constant-time over the decoded
// digest, so a wrong signature cannot be distinguished by timing.
func VerifyHMACSHA256Base64(payload []byte, signature, secret string) error {
	if len(payload) == 0 || strings.TrimSpace(signature) == "" || strings.TrimSpace(secret) == "" {
		return errors.New("provider signature inputs are required")
	}
	digest := hmac.New(sha256.New, []byte(secret))
	_, _ = digest.Write(payload)
	expected := digest.Sum(nil)
	provided := strings.TrimSpace(signature)
	provided = strings.TrimSpace(strings.TrimPrefix(provided, "HMACSHA256="))
	var decoded []byte
	if raw, err := base64.StdEncoding.DecodeString(provided); err == nil {
		decoded = raw
	} else if raw, err := hex.DecodeString(provided); err == nil {
		decoded = raw
	} else {
		return errors.New("provider signature is not base64 or hex")
	}
	if len(decoded) != len(expected) || subtle.ConstantTimeCompare(decoded, expected) != 1 {
		return errors.New("provider signature verification failed")
	}
	return nil
}
