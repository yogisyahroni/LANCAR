// Package actors menyediakan skema PostgreSQL sekali pakai dan aktor sintetis
// untuk test skenario multi-pihak (AGENTS.md bagian 15).
//
// Test memakai env service lebih dulu, lalu TEMBUS_TEST_DATABASE_URL. Bila
// keduanya kosong test di-skip, bukan gagal, kecuali service memang mewajibkan
// database lewat env sendiri.
package actors

import (
	"crypto/rand"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Actor adalah identitas sintetis dengan peran bisnis. ID selalu UUID v4.
type Actor struct {
	Role string
	ID   string
}

// NewActor membuat aktor sintetis baru dengan UUID acak.
func NewActor(role string) Actor {
	return Actor{Role: role, ID: NewUUID()}
}

// NewUUID mengembalikan UUID v4 acak tanpa dependensi luar.
func NewUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("actors: crypto/rand failed: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Schema adalah schema PostgreSQL sekali pakai beserta pool yang seluruh
// koneksinya memakai search_path ke schema tersebut.
type Schema struct {
	T    *testing.T
	Name string
	DSN  string
	DB   *sql.DB

	admin *sql.DB
}

// NewSchema membuka database test service, membuat schema terisolasi, lalu
// menjalankan DDL di dalamnya. Schema di-drop dan pool ditutup lewat t.Cleanup.
func NewSchema(t *testing.T, serviceEnv string, ddl ...string) *Schema {
	t.Helper()
	base := strings.TrimSpace(os.Getenv(serviceEnv))
	if base == "" {
		base = strings.TrimSpace(os.Getenv("TEMBUS_TEST_DATABASE_URL"))
	}
	if base == "" {
		t.Skipf("%s and TEMBUS_TEST_DATABASE_URL are not configured", serviceEnv)
	}

	admin, err := sql.Open("postgres", base)
	if err != nil {
		t.Fatalf("actors: open admin db: %v", err)
	}
	closeAdmin := func() {
		if err := admin.Close(); err != nil {
			t.Errorf("actors: close admin db after setup failure: %v", err)
		}
	}
	if err := admin.Ping(); err != nil {
		closeAdmin()
		t.Fatalf("actors: ping admin db: %v", err)
	}

	name := "scenario_" + strings.ReplaceAll(NewUUID(), "-", "")
	if _, err := admin.Exec("CREATE SCHEMA " + name); err != nil {
		closeAdmin()
		t.Fatalf("actors: create schema: %v", err)
	}
	dropSchema := func() {
		if _, err := admin.Exec("DROP SCHEMA " + name + " CASCADE"); err != nil {
			t.Errorf("actors: drop schema %s after setup failure: %v", name, err)
		}
	}
	dsn, err := withSearchPath(base, name)
	if err != nil {
		dropSchema()
		closeAdmin()
		t.Fatalf("actors: scope dsn: %v", err)
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		dropSchema()
		closeAdmin()
		t.Fatalf("actors: open schema db: %v", err)
	}
	db.SetMaxOpenConns(8)
	if err := db.Ping(); err != nil {
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("actors: close schema pool after setup failure: %v", closeErr)
		}
		dropSchema()
		closeAdmin()
		t.Fatalf("actors: ping schema db: %v", err)
	}

	s := &Schema{T: t, Name: name, DSN: dsn, DB: db, admin: admin}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("actors: close schema pool: %v", err)
		}
		if _, err := admin.Exec("DROP SCHEMA " + name + " CASCADE"); err != nil {
			t.Errorf("actors: drop schema %s: %v", name, err)
		}
		if err := admin.Close(); err != nil {
			t.Errorf("actors: close admin pool: %v", err)
		}
	})

	for i, statement := range ddl {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("actors: ddl[%d] failed: %v", i, err)
		}
	}
	return s
}

// Exec menjalankan pernyataan dan menggagalkan test bila ada error.
func (s *Schema) Exec(query string, args ...any) sql.Result {
	s.T.Helper()
	result, err := s.DB.Exec(query, args...)
	if err != nil {
		s.T.Fatalf("actors: exec failed: %v", err)
	}
	return result
}

// Int menjalankan query skalar BIGINT dan menggagalkan test bila ada error.
func (s *Schema) Int(query string, args ...any) int64 {
	s.T.Helper()
	var value int64
	if err := s.DB.QueryRow(query, args...).Scan(&value); err != nil {
		s.T.Fatalf("actors: scalar query failed: %v", err)
	}
	return value
}

// String menjalankan query skalar teks dan menggagalkan test bila ada error.
func (s *Schema) String(query string, args ...any) string {
	s.T.Helper()
	var value string
	if err := s.DB.QueryRow(query, args...).Scan(&value); err != nil {
		s.T.Fatalf("actors: scalar query failed: %v", err)
	}
	return value
}

// Clock adalah jam yang bisa dikendalikan test tanpa sleep.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

// NewClock membuat jam mulai dari waktu yang diberikan (UTC).
func NewClock(start time.Time) *Clock {
	return &Clock{now: start.UTC()}
}

// Now mengembalikan waktu jam saat ini.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance memajukan jam dan mengembalikan waktu baru.
func (c *Clock) Advance(d time.Duration) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	return c.now
}

func withSearchPath(base, schema string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String(), nil
}
