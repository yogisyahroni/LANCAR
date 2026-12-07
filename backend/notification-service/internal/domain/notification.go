// Package domain — notification types and validation for the pilot
// notification service (RISK-REM-R2, contract-first).
package domain

import (
	"errors"
	"regexp"
	"strings"
)

var (
	ErrInvalidRequest      = errors.New("invalid notification request")
	ErrUnknownNotification = errors.New("unknown notification")
)

var channelSet = map[string]bool{"push": true, "in_app": true, "whatsapp": true}
var purposeSet = map[string]bool{"order": true, "offer": true, "payout": true, "promo": true, "system": true}
var statusSet = map[string]bool{"pending": true, "sent": true, "read": true, "failed": true}

var safeText = regexp.MustCompile(`^[^<>]{1,}$`)

// EnqueueRequest is the internal enqueue intent. IdempotencyKey makes the
// operation replay-safe: the same key always returns the first result.
type EnqueueRequest struct {
	IdempotencyKey string `json:"idempotency_key"`
	UserID         string `json:"user_id"`
	Channel        string `json:"channel"`
	Purpose        string `json:"purpose"`
	Title          string `json:"title"`
	Body           string `json:"body"`
	CorrelationID  string `json:"correlation_id"`
	DeepLink       string `json:"deep_link"`
}

// Notification is a stored notification row.
type Notification struct {
	ID         string  `json:"id"`
	UserID     string  `json:"user_id"`
	Channel    string  `json:"channel"`
	Purpose    string  `json:"purpose"`
	Title      string  `json:"title"`
	Body       string  `json:"body"`
	Status     string  `json:"status"`
	ReadAt     *string `json:"read_at"`
	CreatedAt  string  `json:"created_at"`
}

// Validate enforces the contract.yaml bounds. Fail-closed: any violation is a 400.
func (r EnqueueRequest) Validate() error {
	if len(r.IdempotencyKey) < 8 || len(r.IdempotencyKey) > 128 {
		return ErrInvalidRequest
	}
	if strings.TrimSpace(r.UserID) == "" || len(r.UserID) > 64 {
		return ErrInvalidRequest
	}
	if !channelSet[r.Channel] {
		return ErrInvalidRequest
	}
	if !purposeSet[r.Purpose] {
		return ErrInvalidRequest
	}
	if strings.TrimSpace(r.Title) == "" || len(r.Title) > 200 || !safeText.MatchString(r.Title) {
		return ErrInvalidRequest
	}
	if len(r.Body) > 1000 || (r.Body != "" && !safeText.MatchString(r.Body)) {
		return ErrInvalidRequest
	}
	if len(r.CorrelationID) > 64 || len(r.DeepLink) > 512 {
		return ErrInvalidRequest
	}
	return nil
}

func IsValidStatus(s string) bool { return statusSet[s] }
