package repository

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"tembus/order-service/internal/domain"
)

// Jalur insiden ke database nyata.
//
// Test unit service membuktikan aturannya; test ini membuktikan repository
// benar-benar menulis ke `safety_incidents` dengan kolom yang ada — bukan hanya
// meniru. Tanpa ini, "insiden bisa dilaporkan" hanya klaim di atas mock.

func openSafetyIncidentDB(t *testing.T) *sqlx.DB {
	t.Helper()
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func seedReporter(t *testing.T, db *sqlx.DB) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	phone := "+62812" + uuid.NewString()[:8]
	if _, err := db.Exec(
		`INSERT INTO users (id, phone_number, full_name, role, created_at, updated_at)
		 VALUES ($1, $2, 'Admin Uji Insiden', 'ops_admin', NOW(), NOW())`,
		userID, phone); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID) })
	return userID
}

func TestSafetyIncidentRepositoryPersistsIncident(t *testing.T) {
	db := openSafetyIncidentDB(t)
	repo := NewSafetyIncidentRepository(db)
	ctx := context.Background()
	reporterID := seedReporter(t, db)

	now := time.Now()
	incident := &domain.SafetyIncident{
		ID:              uuid.New(),
		ReporterID:      reporterID,
		MarketCode:      "JKT",
		Category:        "EMERGENCY_SOS",
		Severity:        domain.SafetySeverityCritical,
		State:           domain.SafetyIncidentOpen,
		EscalationState: "none",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM safety_incidents WHERE id = $1`, incident.ID) })

	if err := repo.Create(ctx, incident); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.GetByID(ctx, incident.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Category != "EMERGENCY_SOS" {
		t.Fatalf("category = %q, want EMERGENCY_SOS", got.Category)
	}
	if got.Severity != domain.SafetySeverityCritical {
		t.Fatalf("severity = %q, want CRITICAL", got.Severity)
	}
	if got.State != domain.SafetyIncidentOpen {
		t.Fatalf("state = %q, want OPEN", got.State)
	}

	// Transisi state juga harus tersimpan, karena insiden perlu ditutup.
	if err := repo.UpdateState(ctx, incident.ID, domain.SafetyIncidentResolved); err != nil {
		t.Fatalf("UpdateState: %v", err)
	}
	after, err := repo.GetByID(ctx, incident.ID)
	if err != nil {
		t.Fatalf("GetByID setelah update: %v", err)
	}
	if after.State != domain.SafetyIncidentResolved {
		t.Fatalf("state = %q, want RESOLVED", after.State)
	}
}

// Insiden yang tidak ada mengembalikan error domain, bukan error SQL mentah.
func TestSafetyIncidentRepositoryNotFound(t *testing.T) {
	db := openSafetyIncidentDB(t)
	repo := NewSafetyIncidentRepository(db)

	_, err := repo.GetByID(context.Background(), uuid.New())
	if err == nil {
		t.Fatal("insiden yang tidak ada harus mengembalikan error")
	}
	if err != domain.ErrSafetyIncidentNotFound {
		t.Fatalf("error = %v, want ErrSafetyIncidentNotFound", err)
	}
}
