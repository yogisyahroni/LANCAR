package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
)

// BUG-DEFER-ROWS-AGREEMENT-001: ketiga pembaca agreement berhenti di
// `for rows.Next()` lalu langsung `return ..., nil`. Bila iterasi berakhir
// karena galat (koneksi putus, statement timeout, backend mati di tengah
// hasil), galat itu hanya terbaca lewat rows.Err() - tanpanya repository
// melaporkan SUKSES dengan data parsial. Untuk endpoint agreement (dokumen
// legal yang dipakai sebagai bukti persetujuan) data parsial yang dilaporkan
// sukses lebih berbahaya daripada galat yang jujur.
//
// Test ini tidak butuh Postgres: driver di bawah mengembalikan galat tepat
// saat iterasi dimulai, seperti koneksi yang terputus sebelum baris pertama.

var errIterasiPutus = errors.New("koneksi putus di tengah iterasi")

type fakeErrDriver struct{}

func (fakeErrDriver) Open(string) (driver.Conn, error) { return fakeErrConn{}, nil }

type fakeErrConn struct{}

func (fakeErrConn) Prepare(string) (driver.Stmt, error) { return fakeErrStmt{}, nil }
func (fakeErrConn) Close() error                        { return nil }
func (fakeErrConn) Begin() (driver.Tx, error)           { return nil, errors.New("tidak dipakai") }

// QueryContext dipakai supaya driver bisa membedakan query hitung dari query
// data. Tanpa ini List() berhenti di COUNT(*) - bukan di loop yang mau diuji -
// sehingga test akan hijau/merah karena alasan yang salah.
func (fakeErrConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(strings.ToUpper(query), "COUNT(*)") {
		return &fakeCountRows{}, nil
	}
	return fakeErrRows{}, nil
}

type fakeErrStmt struct{}

func (fakeErrStmt) Close() error  { return nil }
func (fakeErrStmt) NumInput() int { return -1 }

func (fakeErrStmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, errors.New("tidak dipakai")
}

func (fakeErrStmt) Query([]driver.Value) (driver.Rows, error) { return fakeErrRows{}, nil }

// fakeErrRows tidak pernah menghasilkan baris yang bisa di-Scan; Next()
// langsung mengembalikan galat sehingga loop berhenti karena kegagalan.
type fakeErrRows struct{}

func (fakeErrRows) Columns() []string { return []string{"c"} }
func (fakeErrRows) Close() error      { return nil }
func (fakeErrRows) Next(dest []driver.Value) error {
	return errIterasiPutus
}

// fakeCountRows meniru COUNT(*) yang berhasil: satu baris berisi angka, lalu
// selesai tanpa galat.
type fakeCountRows struct {
	selesai bool
}

func (*fakeCountRows) Columns() []string { return []string{"count"} }
func (*fakeCountRows) Close() error      { return nil }

func (r *fakeCountRows) Next(dest []driver.Value) error {
	if r.selesai {
		return io.EOF
	}
	r.selesai = true
	dest[0] = int64(0)
	return nil
}

var daftarDriverGalat sync.Once

func bukaDBGalat(t *testing.T) *sql.DB {
	t.Helper()
	daftarDriverGalat.Do(func() { sql.Register("agreementerrrows", fakeErrDriver{}) })
	db, err := sql.Open("agreementerrrows", "ignored")
	if err != nil {
		t.Fatalf("open fake db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// TestGetAdminUserIDsMelaporkanGalatIterasi memastikan galat di tengah
// iterasi tidak lagi dilaporkan sebagai daftar admin yang sukses.
func TestGetAdminUserIDsMelaporkanGalatIterasi(t *testing.T) {
	db := bukaDBGalat(t)
	repo := NewPostgresAgreementRepository(db, db)

	ids, err := repo.GetAdminUserIDs(context.Background())
	if err == nil {
		t.Fatalf("GetAdminUserIDs mengembalikan %d id tanpa galat; galat iterasi hilang", len(ids))
	}
	if !errors.Is(err, errIterasiPutus) {
		t.Fatalf("galat iterasi tidak diteruskan, dapat: %v", err)
	}
}

// TestGetByUserIDMelaporkanGalatIterasi sama untuk pembacaan agreement per user.
func TestGetByUserIDMelaporkanGalatIterasi(t *testing.T) {
	db := bukaDBGalat(t)
	repo := NewPostgresAgreementRepository(db, db)

	list, err := repo.GetByUserID(context.Background(), "u-1", "courier")
	if err == nil {
		t.Fatalf("GetByUserID mengembalikan %d agreement tanpa galat; galat iterasi hilang", len(list))
	}
	if !errors.Is(err, errIterasiPutus) {
		t.Fatalf("galat iterasi tidak diteruskan, dapat: %v", err)
	}
}

// TestListMelaporkanGalatIterasi sama untuk daftar agreement admin.
func TestListMelaporkanGalatIterasi(t *testing.T) {
	db := bukaDBGalat(t)
	repo := NewPostgresAgreementRepository(db, db)

	list, total, err := repo.List(context.Background(), 10, 0, "", "")
	if err == nil {
		t.Fatalf("List mengembalikan %d agreement (total %d) tanpa galat; galat iterasi hilang", len(list), total)
	}
	if !errors.Is(err, errIterasiPutus) {
		t.Fatalf("galat iterasi tidak diteruskan, dapat: %v", err)
	}
}
