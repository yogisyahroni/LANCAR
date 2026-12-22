package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"tembus/order-service/internal/domain"
)

// TestListPendingRideAbuseAppealsFiltersAndOrders runs against Postgres rather than a
// mock because everything it asserts lives in SQL: the status predicate, the ordering
// and the LIMIT. A sqlmock test would only prove that a string was sent, not that
// ANY($1) matches the pending set or that ASC puts the oldest appeal first — and the
// ordering is the part an operator depends on, since the briefing sets a 72-hour
// target and a 7-day hard limit, so the appeal closest to breaching has to be on top.
func TestListPendingRideAbuseAppealsFiltersAndOrders(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	// Jangan `defer db.Close()`: defer berjalan SEBELUM t.Cleanup, sehingga
	// setiap pembersihan baris mengenai database yang sudah tertutup
	// ("sql: database is closed") dan - karena galatnya ditelan - sisa barisnya
	// baru terlihat sebagai run kedua yang merah. t.Cleanup berjalan LIFO:
	// pendaftaran paling awal = eksekusi paling akhir.
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	subjectID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role)
		VALUES ($1::uuid, $2, 'Abuse appeal queue fixture', 'courier')`,
		subjectID, "+628"+uuid.NewString()[:12]); err != nil {
		t.Fatalf("insert fixture user: %v", err)
	}

	// Every appeal is attached to its own escalation because the schema allows only
	// one open appeal per escalation, and this test needs several open at once.
	mkEscalation := func() string {
		id := uuid.NewString()
		if _, err := db.ExecContext(ctx, `
			INSERT INTO ride_abuse_escalations
				(id, subject_id, action, cases_in_window, window_days, reason, rule_version)
			VALUES ($1::uuid, $2::uuid, 'REFER_TO_REVIEW', 4, 30,
				'repeated cases inside the window; queued for human review', 'abuse-rule-v1')`,
			id, subjectID); err != nil {
			t.Fatalf("insert fixture escalation: %v", err)
		}
		return id
	}

	// Inserted oldest-last on purpose: if the query returned insertion order instead
	// of submitted_at order, the assertion below would catch it.
	//
	// Tanggalnya sengaja dijangkarkan jauh ke masa lalu, bukan relatif terhadap
	// `now`. Akar flake yang ditemukan 2026-12-19: database ini dipakai bersama,
	// dan setelah beberapa run terkumpul 206 appeal pending sementara halaman
	// dibatasi 200 (MaxRideAbuseAppealQueueLimit). Fixture yang memakai
	// `now.Add(-72h)` selalu menjadi yang TERMUDA, sehingga tergusur oleh LIMIT
	// dan test gagal dengan "pending appeals = 1, want 2" — bukan karena filter
	// atau urutannya salah.
	//
	// Menaikkan limit hanya memindahkan ambang dan akan gagal lagi setelah cukup
	// banyak data terkumpul; itu bukan perbaikan akar. Sebagai gantinya fixture
	// dijadikan yang TERTUA di antrean, sehingga selalu masuk halaman pertama
	// berapa pun data yang menumpuk. Jarak antar fixture dipertahankan agar
	// urutan tetap teruji.
	now := time.Now().UTC()
	anchor := now.Add(-365 * 24 * time.Hour)
	type fixture struct {
		id          string
		status      string
		submittedAt time.Time
	}
	appeals := []fixture{
		{id: uuid.NewString(), status: domain.RideAbuseAppealSubmitted, submittedAt: anchor.Add(-72 * time.Hour)},
		{id: uuid.NewString(), status: domain.RideAbuseAppealInReview, submittedAt: anchor.Add(-48 * time.Hour)},
		{id: uuid.NewString(), status: domain.RideAbuseAppealUpheld, submittedAt: now.Add(-24 * time.Hour)},
		{id: uuid.NewString(), status: domain.RideAbuseAppealRejected, submittedAt: now.Add(-12 * time.Hour)},
	}
	for _, a := range appeals {
		escalationID := mkEscalation()
		var reviewedAt any
		var reviewedBy any
		if domain.IsTerminalRideAbuseAppealStatus(a.status) {
			reviewedAt = now
			reviewedBy = subjectID
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO ride_abuse_appeals
				(id, escalation_id, subject_id, reason, status, submitted_at, reviewed_at, reviewed_by)
			VALUES ($1::uuid, $2::uuid, $3::uuid,
				'order recorded as late although the pickup waited 20 minutes at the gate',
				$4, $5, $6, $7)`,
			a.id, escalationID, subjectID, a.status, a.submittedAt, reviewedAt, reviewedBy); err != nil {
			t.Fatalf("insert fixture appeal: %v", err)
		}
	}

	t.Cleanup(func() {
		// Urutan FK: appeal menunjuk escalation, escalation menunjuk subject
		// (users). Menghapus dengan urutan terbalik ditolak FK, dan galat itu
		// tidak boleh ditelan: pembersihan yang gagal diam-diam meninggalkan
		// baris yang membuat run kedua menabrak constraint yang sama.
		for _, a := range appeals {
			if _, err := db.Exec(`DELETE FROM ride_abuse_appeals WHERE id = $1::uuid`, a.id); err != nil {
				t.Errorf("cleanup ride_abuse_appeals: %v", err)
			}
		}
		if _, err := db.Exec(`DELETE FROM ride_abuse_escalations WHERE subject_id = $1::uuid`, subjectID); err != nil {
			t.Errorf("cleanup ride_abuse_escalations: %v", err)
			return
		}
		if _, err := db.Exec(`DELETE FROM users WHERE id = $1::uuid`, subjectID); err != nil {
			t.Errorf("cleanup users: %v", err)
		}
	})

	repo := NewRideAbuseAppealRepository(db)

	// Halaman maksimum, bukan default.
	//
	// Default page adalah 50 baris, dan database ini dipakai bersama oleh banyak
	// test. Setelah beberapa run, sudah ada lebih dari 50 appeal pending lain yang
	// submitted_at-nya LEBIH TUA dari fixture di sini, sehingga fixture (yang
	// paling muda) tergusur oleh LIMIT dan test gagal karena antrean penuh — bukan
	// karena filter status atau urutannya salah. Test ini menguji filter dan
	// urutan, jadi ia harus meminta halaman yang cukup besar untuk melihat
	// fixture-nya sendiri; perilaku default dan clamp diuji terpisah di bawah.
	got, err := repo.ListPendingRideAbuseAppeals(ctx, MaxRideAbuseAppealQueueLimit)
	if err != nil {
		t.Fatalf("ListPendingRideAbuseAppeals: %v", err)
	}

	pending := map[string]bool{}
	for _, status := range domain.PendingRideAbuseAppealStatuses() {
		pending[status] = true
	}
	seen := map[string]bool{}
	for _, appeal := range got {
		if appeal.SubjectID != subjectID {
			continue
		}
		if !pending[appeal.Status] {
			t.Fatalf("queue returned a decided appeal: status=%s id=%s", appeal.Status, appeal.ID)
		}
		seen[appeal.ID] = true
	}
	// Exactly the two open fixtures, and neither terminal one.
	if want := 2; len(seen) != want {
		t.Fatalf("pending appeals for fixture subject = %d, want %d (seen=%v)", len(seen), want, seen)
	}
	if !seen[appeals[0].id] || !seen[appeals[1].id] {
		t.Fatalf("queue must contain both open appeals, got %v", seen)
	}
	if seen[appeals[2].id] || seen[appeals[3].id] {
		t.Fatalf("queue must exclude decided appeals, got %v", seen)
	}

	// Oldest first: the -72h SUBMITTED appeal must precede the -48h IN_REVIEW one.
	var order []string
	for _, appeal := range got {
		if appeal.SubjectID == subjectID {
			order = append(order, appeal.ID)
		}
	}
	if len(order) >= 2 && order[0] != appeals[0].id {
		t.Fatalf("queue must be oldest first: got %v, want the 72h-old appeal first", order)
	}

	// The clamp is the repository's job, so asking for more than the ceiling must
	// still return a page rather than the whole table.
	clamped, err := repo.ListPendingRideAbuseAppeals(ctx, 10_000)
	if err != nil {
		t.Fatalf("ListPendingRideAbuseAppeals with a huge limit: %v", err)
	}
	if len(clamped) > MaxRideAbuseAppealQueueLimit {
		t.Fatalf("limit was not clamped: got %d rows, ceiling %d", len(clamped), MaxRideAbuseAppealQueueLimit)
	}

	// A non-positive limit means "default page", not "everything".
	defaulted, err := repo.ListPendingRideAbuseAppeals(ctx, -5)
	if err != nil {
		t.Fatalf("ListPendingRideAbuseAppeals with a negative limit: %v", err)
	}
	if len(defaulted) > DefaultRideAbuseAppealQueueLimit {
		t.Fatalf("negative limit did not fall back to the default page: got %d", len(defaulted))
	}
}
