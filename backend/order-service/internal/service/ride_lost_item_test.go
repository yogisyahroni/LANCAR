package service

import (
	"errors"
	"strings"
	"testing"
)

// RH-017 AC3: a lost-item report creates a case and connects both parties
// without exposing a phone number. The second half is the load-bearing one:
// a case that stores "call me on 0812..." leaks a contact into the admin
// console, which is precisely what the masked-call requirement exists to stop.
func TestNewRideLostItemCaseMasksContactDetails(t *testing.T) {
	caseRow, err := NewRideLostItemCase(RideLostItemReport{
		OrderID:     "6f1c2a10-1111-4a2b-9c3d-000000000001",
		OpenedBy:    "6f1c2a10-2222-4a2b-9c3d-000000000002",
		Description: "Tas hitam ketinggalan di jok belakang. Hubungi 0812 3456 7890 atau https://wa.me/628123456789",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Contains(caseRow.Description, "0812") {
		t.Fatalf("phone number survived masking: %q", caseRow.Description)
	}
	if strings.Contains(caseRow.Description, "wa.me") {
		t.Fatalf("chat link survived masking: %q", caseRow.Description)
	}
	if caseRow.Description != maskContactDetails(caseRow.Description) {
		t.Fatal("stored description is not the masked form, so masking is not idempotent")
	}
	// The useful part of the report must survive: an operator still needs to
	// know what went missing and where.
	if !strings.Contains(caseRow.Description, "Tas hitam") {
		t.Fatalf("masking destroyed the item description: %q", caseRow.Description)
	}
}

func TestNewRideLostItemCaseUsesTheCategoryTheAdminQueueRoutes(t *testing.T) {
	caseRow, err := NewRideLostItemCase(RideLostItemReport{
		OrderID:     "order-1",
		OpenedBy:    "user-1",
		Description: "Dompet tertinggal.",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if caseRow.Category != RideLostItemCategory {
		t.Fatalf("category = %q, want %q", caseRow.Category, RideLostItemCategory)
	}
	// disputes.controller.ts:259 treats a category containing "hilang" as a
	// lost-item claim, so the literal must keep that substring.
	if !strings.Contains(caseRow.Category, "hilang") {
		t.Fatalf("category %q would not be routed as a lost-item claim", caseRow.Category)
	}
	if caseRow.Status != RideLostItemOpenStatus {
		t.Fatalf("status = %q, want %q", caseRow.Status, RideLostItemOpenStatus)
	}
}

func TestNewRideLostItemCaseKeepsEvidenceAndDropsBlanks(t *testing.T) {
	caseRow, err := NewRideLostItemCase(RideLostItemReport{
		OrderID:      "order-1",
		OpenedBy:     "user-1",
		Description:  "Kunci tertinggal.",
		EvidenceURLs: []string{"https://cdn.example/photo.jpg", "   ", ""},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(caseRow.EvidenceURLs) != 1 {
		t.Fatalf("evidence = %v, want the single non-blank url", caseRow.EvidenceURLs)
	}
	if caseRow.EvidenceURLs[0] != "https://cdn.example/photo.jpg" {
		t.Fatalf("evidence = %q, want the trimmed url", caseRow.EvidenceURLs[0])
	}
}

func TestNewRideLostItemCaseRejectsUnusableReports(t *testing.T) {
	cases := map[string]RideLostItemReport{
		"missing order":     {OpenedBy: "user-1", Description: "Dompet."},
		"missing reporter":  {OrderID: "order-1", Description: "Dompet."},
		"empty description": {OrderID: "order-1", OpenedBy: "user-1", Description: "   "},
		"oversized description": {
			OrderID:     "order-1",
			OpenedBy:    "user-1",
			Description: strings.Repeat("a", maxLostItemDescriptionRunes+1),
		},
	}
	for name, report := range cases {
		if _, err := NewRideLostItemCase(report); err == nil {
			t.Fatalf("%s: expected a rejection", name)
		}
	}
}

func TestNewRideLostItemCaseOversizeIsTheSpecificError(t *testing.T) {
	_, err := NewRideLostItemCase(RideLostItemReport{
		OrderID:     "order-1",
		OpenedBy:    "user-1",
		Description: strings.Repeat("b", maxLostItemDescriptionRunes+1),
	})
	if !errors.Is(err, ErrRideLostItemDescriptionTooLong) {
		t.Fatalf("err = %v, want ErrRideLostItemDescriptionTooLong", err)
	}
}
