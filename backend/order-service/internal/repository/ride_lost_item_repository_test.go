package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"tembus/order-service/internal/domain"
)

// A lost-item case must land in the existing disputes table with the columns
// the admin queue reads. This pins the insert so a refactor cannot silently
// drop evidence_urls or write a different category.
func TestCreateRideLostItemCaseInsertsIntoDisputes(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO disputes")).
		WithArgs(
			"11111111-1111-1111-1111-111111111111",
			"22222222-2222-2222-2222-222222222222",
			domain.RideLostItemCategory,
			"Tas hitam tertinggal di jok belakang.",
			sqlmock.AnyArg(), // pq.Array of evidence urls
			domain.RideLostItemOpenStatus,
		).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("33333333-3333-3333-3333-333333333333"))

	repo := NewRideLostItemRepository(db)
	id, err := repo.CreateRideLostItemCase(context.Background(), domain.RideLostItemCase{
		OrderID:      "11111111-1111-1111-1111-111111111111",
		OpenedBy:     "22222222-2222-2222-2222-222222222222",
		Category:     domain.RideLostItemCategory,
		Description:  "Tas hitam tertinggal di jok belakang.",
		EvidenceURLs: []string{"https://cdn.example/photo.jpg"},
		Status:       domain.RideLostItemOpenStatus,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "33333333-3333-3333-3333-333333333333" {
		t.Fatalf("id = %q, want the id the insert returned", id)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("insert did not match expectations: %v", err)
	}
}

// The ride path must not be able to write an arbitrary dispute category into
// the operator queue. Rejecting before the query means a caller cannot use this
// entry point to file, say, a refund dispute.
func TestCreateRideLostItemCaseRejectsForeignCategory(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewRideLostItemRepository(db)
	_, err = repo.CreateRideLostItemCase(context.Background(), domain.RideLostItemCase{
		OrderID:     "11111111-1111-1111-1111-111111111111",
		OpenedBy:    "22222222-2222-2222-2222-222222222222",
		Category:    "refund",
		Description: "not a lost item",
		Status:      domain.RideLostItemOpenStatus,
	})
	if !errors.Is(err, domain.ErrRideLostItemInvalidInput) {
		t.Fatalf("err = %v, want ErrRideLostItemInvalidInput", err)
	}
	// No statement may have been issued.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("a rejected category must not reach the database: %v", err)
	}
}

func TestCreateRideLostItemCaseRejectsMissingIdentifiers(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewRideLostItemRepository(db)

	cases := map[string]domain.RideLostItemCase{
		"no order": {
			OpenedBy: "22222222-2222-2222-2222-222222222222",
			Category: domain.RideLostItemCategory,
			Status:   domain.RideLostItemOpenStatus,
		},
		"no opener": {
			OrderID:  "11111111-1111-1111-1111-111111111111",
			Category: domain.RideLostItemCategory,
			Status:   domain.RideLostItemOpenStatus,
		},
	}
	for name, item := range cases {
		if _, err := repo.CreateRideLostItemCase(context.Background(), item); !errors.Is(err, domain.ErrRideLostItemInvalidInput) {
			t.Fatalf("%s: err = %v, want ErrRideLostItemInvalidInput", name, err)
		}
	}
}
