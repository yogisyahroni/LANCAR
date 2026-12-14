package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// F6: penyimpanan data penumpang untuk ride yang dipesan orang lain.
//
// Tabel ini dipisahkan dari `orders` karena masa simpannya berbeda. Nomor
// telepon penumpang hanya berguna selama trip; riwayat perjalanan harus tetap
// ada bertahun-tahun. Kalau nomor menjadi kolom `orders`, satu-satunya cara
// menghapusnya adalah mengubah riwayat — atau membiarkannya selamanya.
//
// Penyimpanan bersifat idempoten pada kunci primer order_id: replay permintaan
// yang sama memperbarui baris yang sama, tidak pernah membuat baris kedua.
// Log di berkas ini tidak pernah memuat nama atau nomor telepon; yang dicatat
// hanya order id dan hubungan, karena keduanya bukan data pribadi.
type rideBookedPassengerRepository struct {
	db *sql.DB
}

// NewRideBookedPassengerRepository menyambungkan penyimpanan penumpang ride.
//
// Satu *sql.DB (writer) sudah cukup: penulisan terjadi sekali saat order dibuat,
// pembacaan terjadi saat driver ditugaskan — keduanya harus melihat baris yang
// sama, jadi tidak ada yang dialihkan ke replika baca.
func NewRideBookedPassengerRepository(db *sql.DB) domain.RideBookedPassengerRepository {
	return &rideBookedPassengerRepository{db: db}
}

// SaveRideBookedPassenger menyimpan data penumpang untuk satu order.
//
// Nilai relationship, nama, dan telepon di sini SUDAH lolos
// domain.ValidateRideBookForOther. Penyimpanan tidak memvalidasi ulang aturan
// bisnis (itu akan menjadi dua sumber kebenaran), tetapi ia tetap menjaga
// invariant penyimpanan: relationship harus berasal dari daftar tertutup, dan
// persetujuan harus punya waktu. Pelanggaran itu berarti pemanggil melewati
// validasi, dan lebih baik gagal di sini daripada menyimpan data yang tidak bisa
// dipertanggungjawabkan.
func (r *rideBookedPassengerRepository) SaveRideBookedPassenger(ctx context.Context, p domain.RideBookedPassenger) error {
	if p.OrderID == "" {
		return fmt.Errorf("%w: order id wajib diisi", domain.ErrRideBookedPassengerInvalid)
	}
	if p.BookedByID == "" {
		return fmt.Errorf("%w: pemesan wajib diketahui", domain.ErrRideBookedPassengerInvalid)
	}
	if !domain.IsKnownRidePassengerRelationship(p.Relationship) {
		return fmt.Errorf("%w: hubungan penumpang %q tidak dikenal",
			domain.ErrRideBookedPassengerInvalid, p.Relationship)
	}
	if p.Relationship == domain.RidePassengerSelf {
		// Jalur self tidak mengumpulkan data pihak lain. Menyimpan nama/telepon di
		// sini berarti menyalin data pemesan ke tabel yang justru dibuat untuk
		// membatasi data pihak ketiga.
		if p.PassengerName != "" || p.PassengerPhone != "" {
			return fmt.Errorf("%w: jalur 'self' tidak boleh menyimpan data penumpang lain",
				domain.ErrRideBookedPassengerInvalid)
		}
	} else {
		if p.PassengerName == "" {
			return fmt.Errorf("%w: nama penumpang wajib diisi", domain.ErrRideBookedPassengerInvalid)
		}
		if !p.ConsentGiven {
			return fmt.Errorf("%w: persetujuan penumpang wajib ada", domain.ErrRideBookedPassengerInvalid)
		}
	}

	var passengerID any
	if p.PassengerID != "" {
		passengerID = p.PassengerID
	}

	// ON CONFLICT pada order_id: replay permintaan yang sama menimpa baris yang
	// sama. `created_at` tidak disentuh supaya waktu pesanan asli tidak bergeser
	// hanya karena klien mengirim ulang request yang sama.
	const query = `
		INSERT INTO ride_booked_passengers (
			order_id, booked_by_id, passenger_id, relationship,
			passenger_name, passenger_phone, consent_given, consent_at, updated_at
		) VALUES (
			$1::uuid, $2::uuid, $3::uuid, $4,
			$5, $6, $7, CASE WHEN $7 THEN now() ELSE NULL END, now()
		)
		ON CONFLICT (order_id) DO UPDATE SET
			booked_by_id    = EXCLUDED.booked_by_id,
			passenger_id    = EXCLUDED.passenger_id,
			relationship    = EXCLUDED.relationship,
			passenger_name  = EXCLUDED.passenger_name,
			passenger_phone = EXCLUDED.passenger_phone,
			consent_given   = EXCLUDED.consent_given,
			consent_at      = EXCLUDED.consent_at,
			updated_at      = now()`

	// Nomor telepon dikirim apa adanya (sudah dinormalisasi domain). Nilai kosong
	// dikirim sebagai NULL sebab constraint purge mengharuskan: nomor ada, atau
	// nomor dihapus beserta waktunya.
	var phone any
	if p.PassengerPhone != "" {
		phone = p.PassengerPhone
	}

	if _, err := r.db.ExecContext(ctx, query,
		p.OrderID,
		p.BookedByID,
		passengerID,
		string(p.Relationship),
		p.PassengerName,
		phone,
		p.ConsentGiven,
	); err != nil {
		return fmt.Errorf("simpan data penumpang untuk order %s: %w", p.OrderID, err)
	}
	return nil
}

// GetRideBookedPassenger membaca data penumpang satu order.
//
// Mengembalikan (nil, nil) ketika order tidak punya baris penumpang: itu keadaan
// normal untuk jalur `self` dan untuk order lama sebelum fitur ini ada. Pemanggil
// tidak perlu membedakan "tidak ada" dari "error", dan tidak ada yang boleh
// menganggap ketiadaan sebagai kegagalan.
func (r *rideBookedPassengerRepository) GetRideBookedPassenger(ctx context.Context, orderID string) (*domain.RideBookedPassenger, error) {
	if orderID == "" {
		return nil, fmt.Errorf("%w: order id wajib diisi", domain.ErrRideBookedPassengerInvalid)
	}
	if _, err := uuid.Parse(orderID); err != nil {
		return nil, fmt.Errorf("%w: order id tidak sah", domain.ErrRideBookedPassengerInvalid)
	}

	const query = `
		SELECT order_id::text, booked_by_id::text,
		       COALESCE(passenger_id::text, ''), relationship,
		       passenger_name, COALESCE(passenger_phone, ''), consent_given, consent_at
		FROM ride_booked_passengers
		WHERE order_id = $1::uuid`

	var (
		p        domain.RideBookedPassenger
		consent  sql.NullTime
		relation string
	)
	err := r.db.QueryRowContext(ctx, query, orderID).Scan(
		&p.OrderID, &p.BookedByID, &p.PassengerID, &relation,
		&p.PassengerName, &p.PassengerPhone, &p.ConsentGiven, &consent,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("baca data penumpang untuk order %s: %w", orderID, err)
	}

	p.Relationship = domain.RidePassengerRelationship(relation)
	if consent.Valid {
		at := consent.Time
		p.ConsentAt = &at
	}
	return &p, nil
}

// MarkRideBookedPassengerNotified mencatat bahwa penumpang sudah diberitahu.
//
// Idempoten: memanggilnya dua kali hanya memperbarui waktu. Kegagalan di sini
// tidak boleh membatalkan order — order adalah produk yang dibayar, sedangkan
// pemberitahuan adalah kewajiban yang bisa diulang.
func (r *rideBookedPassengerRepository) MarkRideBookedPassengerNotified(ctx context.Context, orderID string) error {
	if _, err := uuid.Parse(orderID); err != nil {
		return fmt.Errorf("%w: order id tidak sah", domain.ErrRideBookedPassengerInvalid)
	}
	const query = `
		UPDATE ride_booked_passengers
		SET notified_at = COALESCE(notified_at, now()), updated_at = now()
		WHERE order_id = $1::uuid`
	if _, err := r.db.ExecContext(ctx, query, orderID); err != nil {
		return fmt.Errorf("catat pemberitahuan penumpang order %s: %w", orderID, err)
	}
	return nil
}

// PurgeRideBookedPassengerPhone menghapus nomor telepon setelah kegunaannya
// habis, tanpa menyentuh riwayat perjalanan.
//
// Inilah alasan tabel ini terpisah dari `orders`: trip tetap ada di riwayat,
// tetapi nomor penumpang hilang. Nama tetap disimpan karena masih dibutuhkan
// untuk menjawab "siapa yang menaiki kendaraan ini" pada sengketa; nomor tidak.
// Idempoten: membersihkan baris yang sudah bersih tidak berbuat apa-apa.
func (r *rideBookedPassengerRepository) PurgeRideBookedPassengerPhone(ctx context.Context, orderID string) error {
	if _, err := uuid.Parse(orderID); err != nil {
		return fmt.Errorf("%w: order id tidak sah", domain.ErrRideBookedPassengerInvalid)
	}
	const query = `
		UPDATE ride_booked_passengers
		SET passenger_phone = NULL,
		    phone_purged_at = COALESCE(phone_purged_at, now()),
		    updated_at = now()
		WHERE order_id = $1::uuid AND passenger_phone IS NOT NULL`
	if _, err := r.db.ExecContext(ctx, query, orderID); err != nil {
		return fmt.Errorf("hapus nomor penumpang order %s: %w", orderID, err)
	}
	return nil
}

// PurgeExpiredRideBookedPassengerPhones membersihkan nomor penumpang untuk trip
// yang sudah lama selesai. Dijalankan sebagai pekerjaan retensi, bukan pada jalur
// permintaan.
//
// `olderThan` adalah batas waktu; pemanggil menentukan berapa lama nomor boleh
// disimpan. Fungsi ini tidak menebak kebijakan retensi sendiri, karena itu
// keputusan pemilik data yang bisa berubah tanpa deploy. Mengembalikan jumlah
// baris yang dibersihkan supaya operator bisa melihat pekerjaannya benar-benar
// berjalan.
func (r *rideBookedPassengerRepository) PurgeExpiredRideBookedPassengerPhones(ctx context.Context, olderThan time.Time) (int64, error) {
	const query = `
		UPDATE ride_booked_passengers p
		SET passenger_phone = NULL,
		    phone_purged_at = now(),
		    updated_at = now()
		FROM orders o
		WHERE p.order_id = o.id
		  AND p.passenger_phone IS NOT NULL
		  AND p.created_at < $1
		  AND o.status IN ('completed', 'cancelled', 'cancelled_by_customer', 'cancelled_by_driver', 'cancelled_no_driver')`
	res, err := r.db.ExecContext(ctx, query, olderThan)
	if err != nil {
		return 0, fmt.Errorf("bersihkan nomor penumpang kedaluwarsa: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, nil
	}
	return affected, nil
}
