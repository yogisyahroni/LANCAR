package domain

import (
	"context"
	"errors"
	"time"
)

// F6: port penyimpanan untuk data penumpang ride "pesan untuk orang lain".
//
// Berkas ini sengaja terpisah dari ride_book_for_other.go. Berkas itu memuat
// ATURAN — kapan pesanan boleh diterima dan data apa yang boleh dibagikan — dan
// aturan itu harus bisa diuji tanpa database. Berkas ini memuat BENTUK data yang
// disimpan, yang dibutuhkan repository dan service. Mencampur keduanya membuat
// aturan keamanan bergantung pada detail penyimpanan, dan itu persis yang
// membuat aturan mudah rusak saat skema berubah.

var ErrRideBookedPassengerInvalid = errors.New("invalid ride booked passenger")

// IsKnownRidePassengerRelationship melaporkan apakah relationship termasuk daftar
// tertutup yang dipakai domain. Ini dipakai lapisan penyimpanan sebagai pagar
// terakhir: database juga punya CHECK constraint, tetapi kesalahan pemetaan di
// aplikasi lebih jelas terlihat sebagai error di sini daripada sebagai
// pelanggaran constraint.
func IsKnownRidePassengerRelationship(r RidePassengerRelationship) bool {
	switch r {
	case RidePassengerSelf, RidePassengerFamily, RidePassengerFriend,
		RidePassengerColleague, RidePassengerOther:
		return true
	default:
		return false
	}
}

// RideBookedPassenger adalah baris `ride_booked_passengers`: data penumpang
// untuk satu order, beserta bukti persetujuannya.
//
// Bentuknya berbeda dari RidePassengerDetails karena tujuannya berbeda. Details
// adalah data yang boleh DIBAGIKAN ke driver; struct ini adalah data yang
// DISIMPAN, termasuk kolom yang tidak boleh pernah sampai ke driver (id pemesan)
// dan kolom yang justru harus tetap ada setelah nomor dihapus (nama, untuk
// menjawab sengketa).
type RideBookedPassenger struct {
	OrderID       string
	BookedByID    string
	PassengerID   string
	Relationship  RidePassengerRelationship
	PassengerName string
	// PassengerPhone kosong berarti nomor sudah dibersihkan sesuai retensi, bukan
	// berarti lupa diisi. Kolom phone_purged_at di database yang membedakannya.
	PassengerPhone string
	ConsentGiven   bool
	ConsentAt      *time.Time
}

// RideBookedPassengerRepository menyimpan dan membaca data penumpang ride.
//
// Semua operasi idempoten pada order_id: replay permintaan yang sama tidak boleh
// menghasilkan dua baris penumpang untuk satu order, karena driver yang membaca
// data ganda tidak tahu mana yang benar.
type RideBookedPassengerRepository interface {
	// SaveRideBookedPassenger menyimpan data penumpang. Replay menimpa baris yang
	// sama, bukan menambah baris baru.
	SaveRideBookedPassenger(ctx context.Context, p RideBookedPassenger) error
	// GetRideBookedPassenger mengembalikan (nil, nil) bila order tidak punya data
	// penumpang — keadaan normal untuk jalur 'self'.
	GetRideBookedPassenger(ctx context.Context, orderID string) (*RideBookedPassenger, error)
	// MarkRideBookedPassengerNotified mencatat bahwa penumpang sudah diberi tahu.
	MarkRideBookedPassengerNotified(ctx context.Context, orderID string) error
	// PurgeRideBookedPassengerPhone menghapus nomor telepon satu order tanpa
	// menghapus riwayat perjalanannya.
	PurgeRideBookedPassengerPhone(ctx context.Context, orderID string) error
	// PurgeExpiredRideBookedPassengerPhones membersihkan nomor untuk trip yang
	// sudah selesai sebelum `olderThan`. Mengembalikan jumlah baris dibersihkan.
	PurgeExpiredRideBookedPassengerPhones(ctx context.Context, olderThan time.Time) (int64, error)
}

// RideBookedPassengerNotifier memberi tahu penumpang bahwa ada perjalanan atas
// namanya.
//
// Ini bukan pelengkap: tanpa pemberitahuan, "persetujuan" hanyalah pernyataan
// pemesan tentang orang yang tidak hadir dalam transaksi. Penumpang berhak tahu
// bahwa namanya dibagikan ke driver, dan berhak menolak sebelum perjalanan.
//
// Implementasi TIDAK boleh mengirim nama atau nomor pemesan di dalam pesan:
// penumpang belum tentu mengenal pemesan, dan pesan yang salah orang adalah
// kebocoran data pribadi pemesan ke pihak ketiga.
type RideBookedPassengerNotifier interface {
	// NotifyRideBookedForPassenger mengirim pemberitahuan ke penumpang untuk satu
	// order. `details` hanya berisi data yang memang boleh diketahui penumpang.
	NotifyRideBookedForPassenger(ctx context.Context, orderID string, details RidePassengerDetails) error
}
