package domain

import (
	"time"
)

type UserStatus string

const (
	StatusActive              UserStatus = "active"
	StatusInactive            UserStatus = "inactive"
	StatusSuspended           UserStatus = "suspended"
	StatusPendingVerification UserStatus = "pending_verification"
)

type UserRole string

const (
	RoleCustomer UserRole = "customer"
	RoleCourier  UserRole = "courier"
	// FOOD-BIKE-002 + FB-119: merchant food — chat customer↔merchant.
	RoleMerchant UserRole = "merchant"
	// Merchant Portal staff authenticate through the merchant-specific web
	// session flow. Their outlet role and capabilities remain canonical in
	// merchant_staff; this role only identifies the account class at auth time.
	RoleMerchantStaff UserRole = "merchant_staff"
	RoleAdmin         UserRole = "admin"
	RoleSuperAdmin    UserRole = "super_admin"
	RoleFinance       UserRole = "finance"
)

type User struct {
	ID                   string     `json:"id" db:"id"`
	PhoneNumber          string     `json:"phone_number" db:"phone_number"`
	Email                *string    `json:"email" db:"email"`
	FullName             string     `json:"full_name" db:"full_name"`
	Gender               *string    `json:"gender,omitempty" db:"gender"`
	PhotoURL             *string    `json:"photo_url" db:"photo_url"`
	Role                 UserRole   `json:"role" db:"role"`
	Status               UserStatus `json:"status" db:"status"`
	ReferralCode         *string    `json:"referral_code" db:"referral_code"`
	ReferredBy           *string    `json:"referred_by" db:"referred_by"`
	PasswordHash         *string    `json:"-" db:"password_hash"`
	PINHash              *string    `json:"-" db:"pin_hash"`
	IsVerified           bool       `json:"is_verified" db:"is_verified"`
	TOTPSecret           *string    `json:"-" db:"totp_secret"`
	Is2FAEnabled         bool       `json:"is_2fa_enabled" db:"is_2fa_enabled"`
	TOTPBackupCodes      []string   `json:"-" db:"totp_backup_codes"`
	LastLoginAt          *time.Time `json:"last_login_at" db:"last_login_at"`
	StoreName            *string    `json:"store_name" db:"store_name"`
	DefaultPickupAddress *string    `json:"default_pickup_address" db:"default_pickup_address"`
	AWBSenderName        *string    `json:"awb_sender_name" db:"awb_sender_name"`
	AWBSenderCode        *string    `json:"awb_sender_code" db:"awb_sender_code"`
	// Profile photo lock — hanya admin yang bisa set, kurir tidak bisa update sendiri setelah dikunci
	ProfilePhotoLockedAt *time.Time `json:"profile_photo_locked_at,omitempty" db:"profile_photo_locked_at"`
	ProfilePhotoSetBy    *string    `json:"profile_photo_set_by,omitempty" db:"profile_photo_set_by"`
	BankName             *string    `json:"bank_name,omitempty" db:"bank_code"`
	BankAccountNumber    *string    `json:"bank_account_number,omitempty" db:"bank_account_number"`
	BankAccountHolder    *string    `json:"bank_account_holder,omitempty" db:"bank_account_name"`
	BankVerified         bool       `json:"bank_verified" db:"bank_verified"`
	CreatedAt            time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at" db:"updated_at"`
}

type OTPLog struct {
	ID          string    `json:"id" db:"id"`
	PhoneNumber string    `json:"phone_number" db:"phone_number"`
	Code        string    `json:"code" db:"code"`
	ExpiresAt   time.Time `json:"expires_at" db:"expires_at"`
	IsUsed      bool      `json:"is_used" db:"is_used"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
}
