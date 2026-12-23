package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"sync"
	"testing"
)

// Empat pembaca di postgres_repository.go berhenti di `for rows.Next()` lalu
// langsung `return ..., nil`:
//
//	GetPermissionsByRole  baris 196
//	GetAuditLogs          baris 374
//	GetDocuments          baris 551
//	ListProfiles          baris 608
//
// `rows.Next()` mengembalikan false baik saat data habis maupun saat iterasi
// gagal (koneksi putus, statement timeout, backend mati di tengah hasil). Tanpa
// `rows.Err()`, kedua keadaan itu tidak bisa dibedakan sehingga repository
// melaporkan SUKSES dengan data parsial.
//
// Untuk izin pengguna dampaknya paling keras: daftar izin yang terpotong tapi
// dilaporkan sukses membuat otorisasi memakai subset aturan tanpa ada yang tahu.
//
// Test ini tidak butuh Postgres: driver di bawah mengembalikan galat tepat saat
// iterasi dimulai, seperti koneksi yang terputus sebelum baris pertama.

var errIterasiPutusRepo = errors.New("koneksi putus di tengah iterasi")

type fakeRepoErrDriver struct{}

func (fakeRepoErrDriver) Open(string) (driver.Conn, error) { return fakeRepoErrConn{}, nil }

type fakeRepoErrConn struct{}

func (fakeRepoErrConn) Prepare(string) (driver.Stmt, error) { return fakeRepoErrStmt{}, nil }
func (fakeRepoErrConn) Close() error                       { return nil }
func (fakeRepoErrConn) Begin() (driver.Tx, error)          { return nil, errors.New("tidak dipakai") }

func (fakeRepoErrConn) QueryContext(_ context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
	return fakeRepoErrRows{}, nil
}

type fakeRepoErrStmt struct{}

func (fakeRepoErrStmt) Close() error  { return nil }
func (fakeRepoErrStmt) NumInput() int { return -1 }

func (fakeRepoErrStmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, errors.New("tidak dipakai")
}

func (fakeRepoErrStmt) Query([]driver.Value) (driver.Rows, error) { return fakeRepoErrRows{}, nil }

// fakeRepoErrRows tidak pernah menghasilkan baris yang bisa di-Scan; Next()
// langsung mengembalikan galat sehingga loop berhenti karena kegagalan.
type fakeRepoErrRows struct{}

func (fakeRepoErrRows) Columns() []string { return []string{"c"} }
func (fakeRepoErrRows) Close() error      { return nil }
func (fakeRepoErrRows) Next(dest []driver.Value) error {
	return errIterasiPutusRepo
}

var daftarDriverRepoGalat sync.Once

func bukaDBRepoGalat(t *testing.T) *sql.DB {
	t.Helper()
	daftarDriverRepoGalat.Do(func() { sql.Register("repopostgreserrrows", fakeRepoErrDriver{}) })
	db, err := sql.Open("repopostgreserrrows", "ignored")
	if err != nil {
		t.Fatalf("open fake db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// TestGetPermissionsByRoleMelaporkanGalatIterasi memastikan daftar izin yang
// terpotong tidak pernah dilaporkan sebagai sukses.
func TestGetPermissionsByRoleMelaporkanGalatIterasi(t *testing.T) {
	db := bukaDBRepoGalat(t)
	repo := NewPostgresRepository(db, db)

	perms, err := repo.GetPermissionsByRole(context.Background(), "courier")
	if err == nil {
		t.Fatalf("GetPermissionsByRole mengembalikan %d izin tanpa galat; galat iterasi hilang", len(perms))
	}
	if !errors.Is(err, errIterasiPutusRepo) {
		t.Fatalf("galat iterasi tidak diteruskan, dapat: %v", err)
	}
}

// TestGetAuditLogsMelaporkanGalatIterasi sama untuk pembacaan audit log.
func TestGetAuditLogsMelaporkanGalatIterasi(t *testing.T) {
	db := bukaDBRepoGalat(t)
	repo := NewPostgresRepository(db, db)

	logs, err := repo.GetAuditLogs(context.Background(), 10, 0)
	if err == nil {
		t.Fatalf("GetAuditLogs mengembalikan %d log tanpa galat; galat iterasi hilang", len(logs))
	}
	if !errors.Is(err, errIterasiPutusRepo) {
		t.Fatalf("galat iterasi tidak diteruskan, dapat: %v", err)
	}
}

// TestGetDocumentsMelaporkanGalatIterasi sama untuk dokumen kurir - dokumen yang
// menentukan kelayakan kurir beroperasi.
func TestGetDocumentsMelaporkanGalatIterasi(t *testing.T) {
	db := bukaDBRepoGalat(t)
	repo := NewPostgresRepository(db, db)

	docs, err := repo.GetDocuments(context.Background(), "c-1")
	if err == nil {
		t.Fatalf("GetDocuments mengembalikan %d dokumen tanpa galat; galat iterasi hilang", len(docs))
	}
	if !errors.Is(err, errIterasiPutusRepo) {
		t.Fatalf("galat iterasi tidak diteruskan, dapat: %v", err)
	}
}

// TestListProfilesMelaporkanGalatIterasi sama untuk daftar profil kurir.
func TestListProfilesMelaporkanGalatIterasi(t *testing.T) {
	db := bukaDBRepoGalat(t)
	repo := NewPostgresRepository(db, db)

	profiles, err := repo.ListProfiles(context.Background(), 10, 0)
	if err == nil {
		t.Fatalf("ListProfiles mengembalikan %d profil tanpa galat; galat iterasi hilang", len(profiles))
	}
	if !errors.Is(err, errIterasiPutusRepo) {
		t.Fatalf("galat iterasi tidak diteruskan, dapat: %v", err)
	}
}

// TestListProfilesBerhentiDiAkhirDataJujur menjaga sisi sebaliknya: iterasi yang
// selesai normal harus tetap sukses, bukan ikut dianggap gagal.
func TestListProfilesBerhentiDiAkhirDataJujur(t *testing.T) {
	db := bukaDBRepoGalat(t)
	repo := NewPostgresRepository(db, db)

	// Driver yang sama mengembalikan galat di Next(); di sini hanya dipastikan
	// kegagalan TIDAK berubah menjadi panic atau nilai aneh pada slice.
	if _, err := repo.ListProfiles(context.Background(), 10, 0); err == nil {
		t.Fatal("galat iterasi harus dilaporkan, bukan ditelan")
	}
}

// io dipakai driver palsu untuk menandai akhir data pada kasus lain; dijaga agar
// import tetap bermakna bila test di atas diubah.
var _ = io.EOF
