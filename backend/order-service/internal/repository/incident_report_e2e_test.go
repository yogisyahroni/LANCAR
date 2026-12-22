package repository_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/repository"
	"tembus/order-service/internal/service"
)

// Rantai penuh: laporan insiden -> aturan tanggung jawab -> baris santunan.
//
// Ini menutup celah yang sebelumnya terbuka: `Propose` punya logika dan punya
// permukaan admin untuk mencairkan, tetapi tidak ada jalur apa pun yang
// memicunya. Test ini menjalankan rantai itu terhadap database nyata, bukan mock,
// karena yang dipertanyakan justru "apakah ini benar-benar bisa terjadi".

type benefitTestConfig struct {
	domain.ConfigRepository
	benefitIDR int
}

func (c benefitTestConfig) GetIntConfig(context.Context, string, int) int { return c.benefitIDR }

func TestIncidentReportCreatesDeathBenefitEndToEnd(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	// Jangan `defer db.Close()`: defer berjalan SEBELUM t.Cleanup, sehingga
	// setiap pembersihan baris mengenai database yang sudah tertutup
	// ("sql: database is closed") dan - karena galatnya ditelan - sisa barisnya
	// baru terlihat sebagai run kedua yang merah. t.Cleanup berjalan LIFO:
	// pendaftaran paling awal = eksekusi paling akhir.
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	// Pengguna nyata: users_role_check membatasi peran, jadi seed memakai peran sah.
	reporterID := uuid.New()
	if _, err := db.Exec(
		`INSERT INTO users (id, phone_number, full_name, role, created_at, updated_at)
		 VALUES ($1, $2, 'Admin Uji Rantai', 'ops_admin', NOW(), NOW())`,
		reporterID, "+62813"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, reporterID); err != nil {
			t.Errorf("cleanup pelapor: %v", err)
		}
	})

	// Penerima manfaat juga harus pengguna nyata: kolom beneficiary_user_id punya
	// foreign key ke users, dan santunan untuk orang yang tidak ada tidak boleh
	// bisa dicatat sama sekali.
	beneficiaryID := uuid.New()
	if _, err := db.Exec(
		`INSERT INTO users (id, phone_number, full_name, role, created_at, updated_at)
		 VALUES ($1, $2, 'Penerima Santunan Uji', 'customer', NOW(), NOW())`,
		beneficiaryID, "+62815"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed beneficiary: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, beneficiaryID); err != nil {
			t.Errorf("cleanup penerima manfaat: %v", err)
		}
	})

	incidentRepo := repository.NewSafetyIncidentRepository(db)
	benefitRepo := repository.NewIncidentBenefitRepository(db)
	benefitSvc := service.NewIncidentBenefitService(benefitRepo, benefitTestConfig{benefitIDR: 1_000_000})
	incidentSvc := service.NewSafetyIncidentService(incidentRepo, benefitSvc)

	result, err := incidentSvc.Report(ctx, domain.ReportIncidentRequest{
		ReporterID:    reporterID,
		MarketCode:    "JKT",
		Category:      "EMERGENCY_SOS",
		Severity:      domain.SafetySeverityCritical,
		Victim:        domain.IncidentVictimDriver,
		Outcome:       domain.IncidentOutcomeDeath,
		BeneficiaryID: ptrID(beneficiaryID),
	})
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if result.Incident == nil {
		t.Fatal("insiden tidak terbentuk")
	}
	t.Cleanup(func() {
		// Urutan FK: payout menunjuk insiden. Anak dulu, induk belakangan, dan
		// setiap galat dilaporkan - insiden yang tertinggal membuat run kedua
		// menabrak constraint yang sama.
		if _, err := db.Exec(`DELETE FROM incident_benefit_payouts WHERE incident_id = $1`, result.Incident.ID); err != nil {
			t.Errorf("cleanup incident_benefit_payouts: %v", err)
			return
		}
		if _, err := db.Exec(`DELETE FROM safety_incidents WHERE id = $1`, result.Incident.ID); err != nil {
			t.Errorf("cleanup safety_incidents: %v", err)
		}
	})
	if result.Benefit == nil {
		t.Fatalf("santunan kematian tidak dibuat; alasan: %q", result.BenefitReason)
	}

	// Baris santunan benar-benar ada di database, bukan hanya di memori.
	var stored struct {
		AmountIDR     int64  `db:"amount_idr"`
		Status        string `db:"status"`
		PolicyVersion string `db:"policy_version"`
	}
	if err := db.Get(&stored,
		`SELECT amount_idr, status, policy_version FROM incident_benefit_payouts WHERE incident_id = $1`,
		result.Incident.ID); err != nil {
		t.Fatalf("baca santunan dari database: %v", err)
	}
	if stored.AmountIDR != 1_000_000 {
		t.Fatalf("nominal tersimpan = %d, want 1000000 dari config", stored.AmountIDR)
	}
	if stored.Status != string(domain.IncidentBenefitPending) {
		t.Fatalf("status = %q, want pending (uang tidak berpindah otomatis)", stored.Status)
	}
	if stored.PolicyVersion == "" {
		t.Fatal("policy_version wajib tercatat agar angka yang dibayarkan bisa ditelusuri")
	}
}

// Tanpa config besaran, insiden tetap tercatat dan tidak ada santunan.
func TestIncidentReportWithoutConfiguredBenefitStoresIncidentOnly(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset")
	}
	db, err := sqlx.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	// Jangan `defer db.Close()`: defer berjalan SEBELUM t.Cleanup, sehingga
	// setiap pembersihan baris mengenai database yang sudah tertutup
	// ("sql: database is closed") dan - karena galatnya ditelan - sisa barisnya
	// baru terlihat sebagai run kedua yang merah. t.Cleanup berjalan LIFO:
	// pendaftaran paling awal = eksekusi paling akhir.
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	reporterID := uuid.New()
	if _, err := db.Exec(
		`INSERT INTO users (id, phone_number, full_name, role, created_at, updated_at)
		 VALUES ($1, $2, 'Admin Uji Tanpa Config', 'ops_admin', NOW(), NOW())`,
		reporterID, "+62814"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DELETE FROM users WHERE id = $1`, reporterID); err != nil {
			t.Errorf("cleanup pelapor: %v", err)
		}
	})

	incidentRepo := repository.NewSafetyIncidentRepository(db)
	benefitRepo := repository.NewIncidentBenefitRepository(db)
	benefitSvc := service.NewIncidentBenefitService(benefitRepo, benefitTestConfig{benefitIDR: 0})
	incidentSvc := service.NewSafetyIncidentService(incidentRepo, benefitSvc)

	result, err := incidentSvc.Report(ctx, domain.ReportIncidentRequest{
		ReporterID:    reporterID,
		MarketCode:    "JKT",
		Category:      "EMERGENCY_SOS",
		Severity:      domain.SafetySeverityCritical,
		Victim:        domain.IncidentVictimDriver,
		Outcome:       domain.IncidentOutcomeDeath,
		BeneficiaryID: ptrID(uuid.New()),
	})
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if result.Incident == nil {
		t.Fatal("insiden harus tetap tercatat")
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`DELETE FROM safety_incidents WHERE id = $1`, result.Incident.ID); err != nil {
			t.Errorf("cleanup safety_incidents: %v", err)
		}
	})

	if result.Benefit != nil {
		t.Fatal("santunan tidak boleh dibuat saat besaran belum diatur")
	}
	if result.BenefitReason == "" {
		t.Fatal("alasan harus dinyatakan, bukan null tanpa penjelasan")
	}

	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM incident_benefit_payouts WHERE incident_id = $1`, result.Incident.ID); err != nil {
		t.Fatalf("hitung santunan: %v", err)
	}
	if count != 0 {
		t.Fatalf("baris santunan = %d, want 0 (besaran belum diatur)", count)
	}
	_ = time.Now()
}

func ptrID(id uuid.UUID) *uuid.UUID { return &id }
