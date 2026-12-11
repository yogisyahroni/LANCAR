package domain

import (
	"errors"
	"time"
)

// ErrIdentityHashTaken means another courier profile already claimed this NIK.
var ErrIdentityHashTaken = errors.New("nik already registered to another courier")

type CourierStatus string

const (
	CourierStatusPending   CourierStatus = "pending"
	CourierStatusActive    CourierStatus = "active"
	CourierStatusSuspended CourierStatus = "suspended"
)

type CourierProfile struct {
	ID                 string        `json:"id" db:"id"`
	UserID             string        `json:"user_id" db:"user_id"`
	VehicleType        string        `json:"vehicle_type" db:"vehicle_type"`
	VehiclePlate       string        `json:"vehicle_plate" db:"vehicle_plate"`
	CurrentZoneID      *string       `json:"current_zone_id" db:"current_zone_id"`
	Status             CourierStatus `json:"status" db:"status"`
	OnboardingStatus   string        `json:"onboarding_status" db:"onboarding_status"`
	VerificationStatus string        `json:"verification_status" db:"verification_status"`
	CourierScore       float64       `json:"courier_score" db:"courier_score"`
	// CourierScoreDeprecated mirrors CourierScore under the old JSON key for
	// one release window (LEG-2026-001 decision 5). Never persisted; copy it
	// after every scan. Removing the alias is a separate, explicit step.
	CourierScoreDeprecated *float64   `json:"relay_score,omitempty" db:"-"`
	IsVerified             bool       `json:"is_verified" db:"is_verified"`
	LivenessVerified       bool       `json:"liveness_verified" db:"liveness_verified"`
	VerifiedAt             *time.Time `json:"verified_at" db:"verified_at"`
	CreatedAt              time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at" db:"updated_at"`

	// Identity gate (RH-010). The raw NIK never leaves memory: only its HMAC is
	// persisted, and the verdict cache holds vendor metadata without images.
	NIKHash                      *string    `json:"-" db:"nik_hash"`
	IdentityVerificationAttempts int        `json:"identity_verification_attempts" db:"identity_verification_attempts"`
	IdentityReviewRequired       bool       `json:"identity_review_required" db:"identity_review_required"`
	IdentityVerifiedAt           *time.Time `json:"identity_verified_at,omitempty" db:"identity_verified_at"`
	IdentityVerificationCache    []byte     `json:"-" db:"identity_verification_cache"`
}

type CourierDocument struct {
	ID                 string     `json:"id" db:"id"`
	CourierID          string     `json:"courier_id" db:"courier_id"`
	DocumentType       string     `json:"doc_type" db:"doc_type"` // ktp, sim, stnk, selfie
	DocumentURL        string     `json:"file_url" db:"file_url"`
	DocumentStatus     string     `json:"document_status" db:"document_status"`
	VerificationSource string     `json:"verification_source" db:"verification_source"`
	DocumentNumber     *string    `json:"document_number,omitempty" db:"document_number"`
	IssuedAt           *time.Time `json:"issued_at,omitempty" db:"issued_at"`
	ExpiresAt          *time.Time `json:"expires_at,omitempty" db:"expires_at"`
	RevokedAt          *time.Time `json:"revoked_at,omitempty" db:"revoked_at"`
	IsVerified         bool       `json:"is_verified" db:"is_verified"`
	CreatedAt          time.Time  `json:"created_at" db:"created_at"`
}

type CourierLocalSecurityLog struct {
	ID         string    `json:"id" db:"id"`
	CourierID  string    `json:"courier_id" db:"courier_id"`
	ActionType string    `json:"action_type" db:"action_type"`
	Method     string    `json:"method" db:"method"`
	OrderID    *string   `json:"order_id,omitempty" db:"order_id"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
}
