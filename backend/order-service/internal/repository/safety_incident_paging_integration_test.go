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
)

// Paginasi keyset di database nyata.
//
// Yang dibuktikan bukan "fungsi mengembalikan baris", melainkan sifat yang mudah
// rusak diam-diam: dua halaman berturut-turut TIDAK boleh memuat baris yang sama,
// dan tidak boleh ada baris yang terlewat. OFFSET gagal pada sifat ini begitu ada
// insiden baru masuk di antara dua permintaan.

func openIncidentPagingDB(t *testing.T) *sqlx.DB {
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

func seedPagingIncidents(t *testing.T, db *sqlx.DB, count int) (reporterID uuid.UUID, ids []uuid.UUID) {
	t.Helper()
	reporterID = uuid.New()
	if _, err := db.Exec(
		`INSERT INTO users (id, phone_number, full_name, role, created_at, updated_at)
		 VALUES ($1, $2, 'Admin Uji Paginasi', 'ops_admin', NOW(), NOW())`,
		reporterID, "+62816"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	// Semua baris diberi created_at IDENTIK untuk menguji tie-break id: tanpa
	// tie-break, baris di batas halaman akan hilang.
	base := time.Now().Add(-24 * time.Hour).Truncate(time.Second)
	for i := 0; i < count; i++ {
		id := uuid.New()
		ids = append(ids, id)
		if _, err := db.Exec(
			`INSERT INTO safety_incidents (
				id, reporter_id, market_code, category, severity, state,
				escalation_state, context, created_at, updated_at
			) VALUES ($1, $2, 'JKT', 'EMERGENCY_SOS', 'HIGH', 'OPEN', 'none', '{}'::jsonb, $3, $3)`,
			id, reporterID, base); err != nil {
			t.Fatalf("seed incident: %v", err)
		}
	}

	t.Cleanup(func() {
		for _, id := range ids {
			_, _ = db.Exec(`DELETE FROM incident_benefit_payouts WHERE incident_id = $1`, id)
			_, _ = db.Exec(`DELETE FROM safety_incidents WHERE id = $1`, id)
		}
		_, _ = db.Exec(`DELETE FROM users WHERE id = $1`, reporterID)
	})
	return reporterID, ids
}

// Dua halaman berturut-turut tidak boleh berbagi baris, dan gabungannya harus
// mencakup semua baris yang di-seed.
func TestIncidentListKeysetPagesDoNotOverlapOrLoseRows(t *testing.T) {
	db := openIncidentPagingDB(t)
	repo := repository.NewSafetyIncidentRepository(db)
	ctx := context.Background()
	_, seeded := seedPagingIncidents(t, db, 6)

	// Telusuri SEMUA halaman dengan cursor sampai habis. Database bisa berisi
	// insiden lain dari test atau seed, jadi yang diuji adalah sifatnya:
	// tidak ada baris yang muncul dua kali, dan setiap baris hasil seed muncul.
	var (
		cursor  domain.SafetyIncidentCursor
		pages   int
		allRows []domain.SafetyIncident
	)
	for {
		page, err := repo.List(ctx, domain.SafetyIncidentOpen, cursor, 2)
		if err != nil {
			t.Fatalf("halaman %d: %v", pages+1, err)
		}
		pages++
		if len(page) == 0 {
			break
		}
		allRows = append(allRows, page...)
		if len(page) < 2 {
			break
		}
		last := page[len(page)-1]
		cursor = domain.SafetyIncidentCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		if pages > 50 {
			t.Fatal("paginasi tidak berhenti; cursor tidak maju")
		}
	}

	seen := map[uuid.UUID]int{}
	for _, inc := range allRows {
		seen[inc.ID]++
	}
	for id, n := range seen {
		if n > 1 {
			t.Fatalf("baris %s muncul %d kali antar halaman (keyset bocor)", id, n)
		}
	}
	for _, id := range seeded {
		if seen[id] == 0 {
			t.Fatalf("baris %s terlewat antar halaman", id)
		}
	}
}

// Cursor selalu bergerak mundur: tidak ada baris yang lebih baru dari cursor
// boleh muncul, dan baris seed tidak boleh terulang.
//
// Ini bukan "harus kosong": database pengujian bisa berisi insiden lain dari test
// sebelumnya, jadi yang diuji adalah sifat keyset-nya, bukan keadaan kosong.
func TestIncidentListCursorAdvancesStrictlyBackward(t *testing.T) {
	db := openIncidentPagingDB(t)
	repo := repository.NewSafetyIncidentRepository(db)
	ctx := context.Background()
	_, seeded := seedPagingIncidents(t, db, 2)

	// Ambil halaman pertama, lalu pakai baris terakhirnya sebagai cursor.
	first, err := repo.List(ctx, domain.SafetyIncidentOpen, domain.SafetyIncidentCursor{}, 2)
	if err != nil {
		t.Fatalf("halaman pertama: %v", err)
	}
	if len(first) == 0 {
		t.Fatal("tidak ada insiden OPEN untuk diuji")
	}
	boundary := first[len(first)-1]
	cursor := domain.SafetyIncidentCursor{CreatedAt: boundary.CreatedAt, ID: boundary.ID}

	next, err := repo.List(ctx, domain.SafetyIncidentOpen, cursor, 10)
	if err != nil {
		t.Fatalf("halaman berikutnya: %v", err)
	}

	seedSet := map[uuid.UUID]bool{}
	for _, id := range seeded {
		seedSet[id] = true
	}
	for _, inc := range next {
		// Tidak boleh ada yang lebih "baru" dari cursor.
		if inc.CreatedAt.After(boundary.CreatedAt) {
			t.Fatalf("baris %s lebih baru dari cursor; keyset mundur", inc.ID)
		}
		if inc.CreatedAt.Equal(boundary.CreatedAt) && inc.ID == boundary.ID {
			t.Fatalf("baris batas %s muncul lagi di halaman berikutnya", inc.ID)
		}
	}

	// Baris seed yang sudah tampil di halaman pertama tidak boleh muncul lagi.
	firstSeen := map[uuid.UUID]bool{}
	for _, inc := range first {
		firstSeen[inc.ID] = true
	}
	for _, inc := range next {
		if firstSeen[inc.ID] && seedSet[inc.ID] {
			t.Fatalf("baris seed %s terulang di halaman berikutnya", inc.ID)
		}
	}
}
