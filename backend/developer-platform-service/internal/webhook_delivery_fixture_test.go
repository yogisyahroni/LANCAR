package platform

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
)

// Fixture rantai webhook delivery untuk test integrasi developer-platform.
//
// Rantainya dalam: developer_webhook_deliveries source_event_id ber-FK ke
// `event_outbox`, antrean event bersama yang dipakai seluruh sistem. Menyisipkan
// ke sana dari test biasa akan mengotori tabel bersama, jadi helper ini hanya
// mau berjalan pada database sekali-pakai.
//
// Syarat (semua harus terpenuhi):
//   - TEMBUS_TEST_DB_DISPOSABLE=true  -> pengakuan eksplisit bahwa DSN ini
//     boleh ditulisi dan dibuang;
//   - DSN tersedia lewat TEMBUS_DEVELOPER_TEST_DATABASE_URL atau
//     TEMBUS_TEST_DATABASE_URL.
//
// Di luar itu test SKIP dengan pesan yang menyebut variabel mana yang kurang.
// Helper ini juga membersihkan SEMUA baris yang dibuatnya di t.Cleanup dengan
// urutan FK terbalik (delivery -> subscription -> client -> user -> outbox),
// walau semuanya ber-ID unik sehingga seharusnya tidak bertabrakan.

// DisposableDBEnv adalah gerbang eksplisit untuk menulis ke event_outbox.
const DisposableDBEnv = "TEMBUS_TEST_DB_DISPOSABLE"

// webhookFixture menyimpan ID yang dibuat supaya cleanup bisa presisi.
type webhookFixture struct {
	UserID         string
	APIClientID    string
	SubscriptionID string
	EventID        string
	DeliveryID     string
}

// openDisposableDB membuka database sekali-pakai atau menghentikan test.
func openDisposableDB(t *testing.T) *sql.DB {
	t.Helper()

	if os.Getenv(DisposableDBEnv) != "true" {
		t.Skipf("skip: %s != true; test ini menulis ke event_outbox sehingga hanya boleh "+
			"berjalan pada database sekali-pakai (set %s=true untuk mengaktifkan)",
			DisposableDBEnv, DisposableDBEnv)
	}

	dsn := os.Getenv("TEMBUS_DEVELOPER_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEMBUS_TEST_DATABASE_URL")
	}
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("DSN wajib di CI saat %s=true (TEMBUS_DEVELOPER_TEST_DATABASE_URL / "+
				"TEMBUS_TEST_DATABASE_URL kosong)", DisposableDBEnv)
		}
		t.Skipf("skip: TEMBUS_DEVELOPER_TEST_DATABASE_URL / TEMBUS_TEST_DATABASE_URL kosong")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// seedWebhookDelivery membuat rantai lengkap dan mengembalikan ID-nya.
func seedWebhookDelivery(t *testing.T, ctx context.Context, db *sql.DB) webhookFixture {
	t.Helper()

	f := webhookFixture{
		UserID:         uuid.NewString(),
		APIClientID:    uuid.NewString(),
		SubscriptionID: uuid.NewString(),
		EventID:        uuid.NewString(),
		DeliveryID:     uuid.NewString(),
	}

	// 1. Pemilik klien API. Nomor telepon unik supaya tidak menabrak fixture lain.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role, status, is_verified)
		VALUES ($1, $2, 'Webhook Fixture Owner', 'merchant', 'active', true)`,
		f.UserID, "+62885"+uuid.NewString()[:8]); err != nil {
		t.Fatalf("seed owner user: %v", err)
	}

	// 2. Klien API developer; client_id varchar unik, secret_hash bytea.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO developer_api_clients (
			id, client_id, owner_user_id, name, environment, secret_hash, scopes
		) VALUES ($1, $2, $3, 'Webhook Retry Fixture', 'sandbox', $4, ARRAY['webhooks:read'])`,
		f.APIClientID, "wfc-"+f.APIClientID[:12], f.UserID, []byte("fixture-hash")); err != nil {
		t.Fatalf("seed api client: %v", err)
	}

	// 3. Langganan webhook milik klien itu.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO developer_webhook_subscriptions (
			id, client_id, endpoint_url, event_types, secret_ciphertext
		) VALUES ($1, $2, 'https://example.test/hook', ARRAY['order.created'], 'fixture-cipher')`,
		f.SubscriptionID, f.APIClientID); err != nil {
		t.Fatalf("seed subscription: %v", err)
	}

	// 4. Event sumber di event_outbox (ANTREAN BERSAMA - alasan gerbang disposable).
	if _, err := db.ExecContext(ctx, `
		INSERT INTO event_outbox (id, aggregate_type, event_type, payload)
		VALUES ($1, 'developer_webhook_fixture', 'order.created', '{}'::jsonb)`,
		f.EventID); err != nil {
		t.Fatalf("seed event_outbox: %v", err)
	}

	// 5. Baris delivery yang sedang gagal.
	if _, err := db.ExecContext(ctx, `
		INSERT INTO developer_webhook_deliveries (
			id, subscription_id, source_event_id, event_type, payload, status, attempt_count
		) VALUES ($1, $2, $3, 'order.created', '{}'::jsonb, 'pending', 1)`,
		f.DeliveryID, f.SubscriptionID, f.EventID); err != nil {
		t.Fatalf("seed delivery: %v", err)
	}

	// Cleanup urutan FK terbalik: anak lebih dulu, induk terakhir.
	t.Cleanup(func() {
		bg := context.Background()
		// Setiap galat DILAPORKAN, bukan dibuang. Pembersihan yang gagal
		// diam-diam meninggalkan baris yang membuat run KEDUA pada database
		// yang sama menabrak constraint yang sama - dan gate dua-run hanya
		// akan melaporkannya sebagai "sisa data" tanpa sebab yang jelas.
		steps := []struct {
			label string
			query string
			arg   interface{}
		}{
			{"developer_webhook_deliveries", `DELETE FROM developer_webhook_deliveries WHERE id = $1`, f.DeliveryID},
			{"developer_webhook_subscriptions", `DELETE FROM developer_webhook_subscriptions WHERE id = $1`, f.SubscriptionID},
			{"developer_api_clients", `DELETE FROM developer_api_clients WHERE id = $1`, f.APIClientID},
			{"event_outbox", `DELETE FROM event_outbox WHERE id = $1`, f.EventID},
			{"users", `DELETE FROM users WHERE id = $1`, f.UserID},
		}
		for _, s := range steps {
			if _, err := db.ExecContext(bg, s.query, s.arg); err != nil {
				t.Errorf("cleanup %s: %v", s.label, err)
				return
			}
		}
	})

	return f
}
