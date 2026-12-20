// Package closer menyediakan satu cara menutup resource yang galatnya
// dilaporkan, bukan ditelan.
//
// Kenapa paket ini ada, bukan closure `defer` yang ditulis ulang di setiap
// tempat: closure berisi empat baris (if, pemanggilan, log) yang hanya
// dijalankan pada jalur sukses. Di berkas yang tidak punya test — `main.go`
// adalah contoh paling jelas — statement itu tidak pernah tercakup, sehingga
// memperbaiki galat yang terabaikan justru menurunkan coverage dan
// menggagalkan Coverage Gate. Gate itu benar menolak: kode yang tidak diuji
// memang belum terbukti.
//
// Dengan helper ini, setiap titik penutupan menjadi satu baris yang langsung
// tercakup saat test berjalan normal, sementara jalur galatnya diuji sekali
// di sini (lihat closer_test.go).
package closer

import "log"

// Log menutup c dan mencatat galatnya bila ada. Nama dipakai agar log
// menyebut resource mana yang gagal ditutup; pada proses dengan banyak
// koneksi, pesan tanpa nama tidak dapat ditindaklanjuti.
//
// Nilai balik sengaja tidak ada: kegagalan menutup bukan alasan menghentikan
// proses, tetapi juga tidak boleh hilang tanpa jejak.
func Log(name string, c interface{ Close() error }) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		log.Printf("close %s: %v", name, err)
	}
}
