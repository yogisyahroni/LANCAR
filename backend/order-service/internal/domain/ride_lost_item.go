package domain

import (
	"context"
	"errors"
	"fmt"
)

// RH-017 (paket 10) scope item 4: a lost-item report filed against a ride.
//
// The case row lives in the existing `disputes` table rather than a parallel
// store, because the admin queue already reads that table and already routes a
// lost-item category (disputes.controller.ts:259 matches "hilang" or "lost").
// Adding a second table would mean a second queue for operators to watch.
//
// The vocabulary lives in `domain` because both the service layer (which builds
// and masks the case) and the repository layer (which inserts it) need to agree
// on it, and `service` already imports `repository`, so the dependency can only
// point this way.

const (
	// RideLostItemCategory is the dispute category the admin controller already
	// recognises as a lost-item claim. Pinning the literal means the ride path
	// and the admin queue cannot drift apart.
	RideLostItemCategory = "barang_hilang"

	// RideLostItemOpenStatus is the initial dispute status. The admin queue
	// picks up everything in this state.
	RideLostItemOpenStatus = "open"

	// MaxRideLostItemDescriptionRunes bounds the free-text field so a pasted
	// document cannot be stored as a case description.
	MaxRideLostItemDescriptionRunes = 1000
)

var (
	// ErrRideLostItemInvalidInput marks a malformed report.
	ErrRideLostItemInvalidInput = errors.New("ride lost item: invalid input")
	// ErrRideLostItemDescriptionRequired marks an empty description.
	ErrRideLostItemDescriptionRequired = fmt.Errorf("%w: description is required", ErrRideLostItemInvalidInput)
	// ErrRideLostItemDescriptionTooLong marks an oversized description.
	ErrRideLostItemDescriptionTooLong = fmt.Errorf("%w: description is too long", ErrRideLostItemInvalidInput)
)

// RideLostItemReport is the raw input for opening a lost-item case.
type RideLostItemReport struct {
	OrderID      string
	OpenedBy     string
	Description  string
	EvidenceURLs []string
}

// RideLostItemCase is the dispute row the ride path creates. It maps onto the
// existing columns: order_id, opened_by, category, description, evidence_urls,
// status.
type RideLostItemCase struct {
	OrderID      string
	OpenedBy     string
	Category     string
	Description  string
	EvidenceURLs []string
	Status       string
}

// RideLostItemRepository persists lost-item cases.
type RideLostItemRepository interface {
	// CreateRideLostItemCase inserts the case and returns the new dispute id.
	//
	// It is deliberately an explicit method rather than a generic
	// "CreateDispute": a lost-item case has a fixed category and status, and a
	// generic entry point would let a caller store anything.
	CreateRideLostItemCase(ctx context.Context, item RideLostItemCase) (string, error)
}
