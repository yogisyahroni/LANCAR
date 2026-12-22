// Package testdb menyediakan helper fixture untuk test integrasi yang benar-benar
// menyentuh Postgres.
//
// Kenapa paket ini ada: pembersihan fixture yang membuang nilai galat dari
// Exec/ExecContext (hasilnya ditampung ke blank identifier) tidak pernah
// melaporkan kegagalannya. Kalau pembersihan gagal - karena FK RESTRICT, trigger
// imutabilitas, atau urutan yang keliru - test tetap hijau, dan kegagalannya baru
// muncul sebagai run kedua yang merah di suite yang sama (persis yang terjadi pada
// fixture refund: docs/bug-sweep/BUG-REFUND-FIXTURE-CLEANUP-001.md). Sisa baris
// juga menumpuk dan membuat run berikutnya gagal dengan galat yang membingungkan.
//
// Helper di sini melaporkan setiap kegagalan lewat t.Errorf, sehingga masalah
// pembersihan terlihat pada run yang menyebabkannya, bukan pada run berikutnya.
package testdb

import (
	"context"
	"database/sql"
	"testing"
)

// Step adalah satu langkah pembersihan.
//
// Query sengaja ditulis di berkas test yang bersangkutan, bukan di sini: urutan FK
// bergantung pada skema tabel yang dibersihkan, dan menyembunyikannya di paket
// bersama membuat urutan itu tidak terbaca saat meninjau test.
type Step struct {
	// Desc menjelaskan langkah dalam bahasa manusia, dipakai di pesan galat.
	Desc string
	// Query adalah pernyataan DELETE/UPDATE yang dijalankan.
	Query string
	// Args adalah parameter untuk Query.
	Args []any
}

// Cleanup menjalankan langkah pembersihan BERURUTAN (anak dulu, induk terakhir)
// dan mendaftarkannya ke t.Cleanup.
//
// Langkah tetap dijalankan seluruhnya walau satu langkah gagal: kegagalan awal
// biasanya mencegah langkah berikutnya berhasil, dan melaporkan semua kegagalan
// sekaligus jauh lebih berguna daripada berhenti pada yang pertama.
func Cleanup(t *testing.T, db *sql.DB, steps ...Step) {
	t.Helper()
	if db == nil {
		t.Errorf("testdb.Cleanup: db nil")
		return
	}
	t.Cleanup(func() {
		bg := context.Background()
		for _, s := range steps {
			if _, err := db.ExecContext(bg, s.Query, s.Args...); err != nil {
				desc := s.Desc
				if desc == "" {
					desc = s.Query
				}
				t.Errorf("cleanup gagal (%s): %v", desc, err)
			}
		}
	})
}

// CleanupRows adalah bentuk ringkas untuk satu tabel: hapus baris berdasarkan
// satu kolom ID.
func CleanupRows(t *testing.T, db *sql.DB, table, idColumn string, id any) {
	t.Helper()
	// Nama tabel dan kolom tidak bisa diparameterkan di SQL, jadi keduanya
	// disisipkan. Karena itu fungsi ini hanya untuk pemanggilan dengan literal
	// dari berkas test, bukan nilai yang berasal dari input.
	Cleanup(t, db, Step{
		Desc:  "hapus " + table + " " + idColumn,
		Query: "DELETE FROM " + table + " WHERE " + idColumn + " = $1",
		Args:  []any{id},
	})
}
