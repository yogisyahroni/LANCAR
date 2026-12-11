package service

import (
	"errors"
	"fmt"
	"strings"
)

// RH-017 (paket 10) scope item 4: a lost-item report filed against a ride.
//
// The disputes table already exists and disputes.controller.ts already routes a
// category containing "hilang" or "lost" through its own lost-item branch, so
// this reuses that table instead of introducing a parallel case store. What is
// new here is the rule that turns a free-text description into a case that is
// safe to persist: any phone number or chat link is masked before it can reach
// the database, because the two parties are meant to be connected through the
// platform and never directly.
//
// The masking policy is intentionally NOT reimplemented here. maskContactDetails
// in chat_service.go is the single source of truth for what counts as contact
// detail, so a future tightening of that rule tightens this path too.

const (
	// RideLostItemCategory is the dispute category the admin controller already
	// recognises as a lost-item claim. Pinning the literal here means the ride
	// path and the admin queue cannot drift apart.
	RideLostItemCategory = "barang_hilang"

	// RideLostItemOpenStatus is the initial dispute status. The admin queue
	// picks up everything in this state.
	RideLostItemOpenStatus = "open"

	// maxLostItemDescriptionRunes bounds the free-text field so a pasted
	// document cannot be stored as a case description.
	maxLostItemDescriptionRunes = 1000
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

// RideLostItemCase is the dispute row the ride path creates.
type RideLostItemCase struct {
	OrderID      string
	OpenedBy     string
	Category     string
	Description  string
	EvidenceURLs []string
	Status       string
}

// NewRideLostItemCase validates a report and builds the case row.
//
// Three rules are enforced here rather than at the caller:
//
//   - the description is masked with the same policy as chat, because someone
//     describing a lost item routinely pastes a phone number to be contacted
//     on, and that field is rendered in the admin console;
//   - the category is fixed to the value the admin dispute controller already
//     recognises, so the case routes without a second mapping;
//   - an empty or oversized description is rejected instead of stored, so the
//     queue never receives a case an operator cannot act on.
func NewRideLostItemCase(report RideLostItemReport) (RideLostItemCase, error) {
	orderID := strings.TrimSpace(report.OrderID)
	openedBy := strings.TrimSpace(report.OpenedBy)
	if orderID == "" {
		return RideLostItemCase{}, fmt.Errorf("%w: order id is required", ErrRideLostItemInvalidInput)
	}
	if openedBy == "" {
		return RideLostItemCase{}, fmt.Errorf("%w: opened_by is required", ErrRideLostItemInvalidInput)
	}

	description := strings.TrimSpace(report.Description)
	if description == "" {
		return RideLostItemCase{}, ErrRideLostItemDescriptionRequired
	}
	if len([]rune(description)) > maxLostItemDescriptionRunes {
		return RideLostItemCase{}, ErrRideLostItemDescriptionTooLong
	}

	// Mask after trimming: a trailing space must not defeat the pattern, and
	// the stored text is what the operator reads.
	masked := strings.TrimSpace(maskContactDetails(description))
	if masked == "" {
		return RideLostItemCase{}, ErrRideLostItemDescriptionRequired
	}

	evidence := make([]string, 0, len(report.EvidenceURLs))
	for _, raw := range report.EvidenceURLs {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		evidence = append(evidence, trimmed)
	}

	return RideLostItemCase{
		OrderID:      orderID,
		OpenedBy:     openedBy,
		Category:     RideLostItemCategory,
		Description:  masked,
		EvidenceURLs: evidence,
		Status:       RideLostItemOpenStatus,
	}, nil
}
