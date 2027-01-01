package provider

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// VerifyWebhook checks the official DOKU notification signature component:
//
//	Client-Id:<id>
//	Request-Id:<id>
//	Request-Timestamp:<RFC3339>
//	Request-Target:<public notification path>
//	Digest:<base64(sha256(raw body))>
//
// The timestamp must be inside the configured replay window and the client id
// must match this deployment. Missing or malformed inputs fail closed.
func (a *DokuAdapter) VerifyWebhook(_ context.Context, request WebhookRequest) error {
	if len(request.Payload) == 0 {
		return errors.New("doku notification payload is required")
	}
	if a.requestTarget == "" {
		return errors.New("doku notification request target is not configured")
	}
	header := request.Header
	if header == nil {
		header = http.Header{}
	}
	clientID := strings.TrimSpace(header.Get("Client-Id"))
	requestID := strings.TrimSpace(header.Get("Request-Id"))
	timestampRaw := strings.TrimSpace(header.Get("Request-Timestamp"))
	if clientID == "" || requestID == "" || timestampRaw == "" {
		return errors.New("doku notification headers are incomplete")
	}
	if subtle.ConstantTimeCompare([]byte(clientID), []byte(a.clientID)) != 1 {
		return errors.New("doku notification client id mismatch")
	}
	if targetHeader := strings.TrimSpace(header.Get("Request-Target")); targetHeader != "" && targetHeader != a.requestTarget {
		return errors.New("doku notification request target mismatch")
	}
	occurredAt, err := time.Parse(time.RFC3339, timestampRaw)
	if err != nil {
		return fmt.Errorf("doku notification timestamp is invalid: %w", err)
	}
	skew := a.now().Sub(occurredAt)
	if skew > a.replayWindow || skew < -a.replayWindow {
		return errors.New("doku notification timestamp is outside the allowed replay window")
	}
	signature := strings.TrimSpace(request.Signature)
	if signature == "" {
		signature = strings.TrimSpace(header.Get("Signature"))
	}
	const prefix = "HMACSHA256="
	if !strings.HasPrefix(signature, prefix) {
		return errors.New("doku notification signature format is invalid")
	}
	digest := sha256.Sum256(request.Payload)
	digestB64 := base64.StdEncoding.EncodeToString(digest[:])
	if headerDigest := strings.TrimSpace(header.Get("Digest")); headerDigest != "" &&
		subtle.ConstantTimeCompare([]byte(headerDigest), []byte(digestB64)) != 1 {
		return errors.New("doku notification digest mismatch")
	}
	component := dokuSignatureComponent(clientID, requestID, timestampRaw, a.requestTarget, digestB64)
	expected := signDokuComponent(a.secretKey, component)
	if subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(signature, prefix)), []byte(expected)) != 1 {
		return errors.New("provider signature verification failed")
	}
	return nil
}

func dokuSignatureComponent(clientID, requestID, timestamp, target, digestB64 string) string {
	lines := []string{
		"Client-Id:" + clientID,
		"Request-Id:" + requestID,
		"Request-Timestamp:" + timestamp,
		"Request-Target:" + target,
	}
	if digestB64 != "" {
		lines = append(lines, "Digest:"+digestB64)
	}
	return strings.Join(lines, "\n")
}

func signDokuComponent(secretKey, component string) string {
	mac := hmac.New(sha256.New, []byte(secretKey))
	_, _ = mac.Write([]byte(component))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
