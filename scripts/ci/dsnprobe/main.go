// Command dsnprobe memastikan sebuah DSN benar-benar bisa dipakai.
//
// Kenapa ini ada, bukan `psql "$dsn" -c 'SELECT 1'`: runner CI tidak dijamin
// memasang klien postgres, dan ketika probe gagal kita perlu tahu APA yang
// gagal. Versi pertama pemeriksaan ini memakai psql dengan stderr dibuang, dan
// akibatnya "psql tidak terpasang" tidak bisa dibedakan dari "database tidak
// terjangkau" — dua masalah yang perbaikannya sangat berbeda. Gate lalu merah
// karena alasan yang salah.
//
// Program ini hanya bergantung pada Go dan lib/pq, keduanya sudah dipakai
// layanan di repo ini.
//
// Usage:
//
//	go run ./scripts/ci/dsnprobe "$TEMBUS_TEST_DATABASE_URL"
//
// Keluar 0 bila koneksi berhasil dan SELECT 1 menjawab; selain itu keluar
// bukan-nol dengan pesan yang menyebut sebabnya.
package main

import (
	"database/sql"
	"fmt"
	"os"
	"time"

	_ "github.com/lib/pq"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: dsnprobe <dsn>")
		os.Exit(2)
	}
	name := "DSN"
	if len(os.Args) > 2 {
		name = os.Args[2]
	}
	dsn := os.Args[1]

	if dsn == "" {
		fmt.Fprintf(os.Stderr, "%s kosong\n", name)
		os.Exit(1)
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s tidak bisa dibuka: %v\n", name, err)
		os.Exit(1)
	}
	defer db.Close()

	db.SetConnMaxLifetime(30 * time.Second)
	db.SetMaxOpenConns(1)

	var one int
	if err := db.QueryRow("SELECT 1").Scan(&one); err != nil {
		fmt.Fprintf(os.Stderr, "%s tidak terjangkau: %v\n", name, err)
		os.Exit(1)
	}
	if one != 1 {
		fmt.Fprintf(os.Stderr, "%s menjawab nilai tak terduga: %d\n", name, one)
		os.Exit(1)
	}

	fmt.Printf("%s terjangkau\n", name)
}
