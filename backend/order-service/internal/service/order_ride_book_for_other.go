package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"tembus/order-service/internal/domain"
)

// F6: jalur pesanan ride untuk orang lain, dari validasi sampai pemberitahuan.
//
// Bagian ini sengaja dipisahkan dari CreateOrder. CreateOrder adalah berkas besar
// yang mengurus quote, pajak, voucher, dan dispatch untuk SEMUA vertikal; aturan
// F6 hanya berlaku untuk ride dan harus bisa dibaca sebagai satu kesatuan utuh.
// Menaruhnya di sini membuat batas keamanannya terlihat: apa yang diperiksa
// sebelum sebuah order boleh disimpan, dan apa yang terjadi sesudahnya.
//
// Tiga keputusan yang menentukan fitur ini aman atau tidak:
//
//  1. Validasi terjadi SEBELUM order disimpan. Menyimpan order lebih dulu lalu
//     memvalidasi penumpang berarti order yatim yang tetap ditagihkan walau data
//     penumpangnya ditolak.
//  2. Kegagalan menyimpan data penumpang membatalkan order — tetapi hanya untuk
//     pesanan untuk ORANG LAIN. Kalau data penumpang tidak bisa disimpan, driver
//     tidak akan pernah tahu siapa yang harus dijemput; perjalanan tanpa nama itu
//     justru risiko yang fitur ini ada untuk mencegah.
//  3. Pemberitahuan ke penumpang bersifat non-fatal. Order adalah produk yang
//     dibayar; pemberitahuan adalah kewajiban yang bisa diulang. Membatalkan trip
//     karena push gagal akan merupakan pemesan tanpa alasan yang bisa ia mengerti.

// ridePassengerBookingInput menyusun input domain dari request HTTP. Ia memisahkan
// "apa yang dikirim klien" dari "apa yang diperiksa domain", sehingga aturan di
// domain tetap bisa diuji tanpa request HTTP.
func ridePassengerBookingInput(userID string, req domain.CreateOrderRequest) domain.RideBookForOtherInput {
	relationship := domain.RidePassengerRelationship(req.PassengerRelationship)
	if relationship == "" {
		// Klien lama tidak mengirim field ini sama sekali. Membaca kosong sebagai
		// "self" menjaga perilaku lama persis seperti sekarang; membaca kosong
		// sebagai "other" akan menuntut data yang belum tentu ada.
		relationship = domain.RidePassengerSelf
	}
	return domain.RideBookForOtherInput{
		Relationship:     relationship,
		PassengerName:    req.PassengerName,
		PassengerPhone:   req.PassengerPhone,
		BookedByID:       userID,
		PassengerID:      req.PassengerID,
		PassengerConsent: req.PassengerConsent,
	}
}

// resolveRidePassenger memvalidasi data penumpang untuk satu order.
//
// Fungsi ini dipanggil HANYA untuk ride. Untuk vertikal lain tidak ada konsep
// "penumpang orang lain", dan memaksakan aturan ini ke parcel/food akan mengubah
// perilaku yang tidak diminta.
//
// Mengembalikan details beserta bool apakah ini pesanan untuk orang lain. Bool
// itu yang dipakai pemanggil untuk memutuskan perlu-tidaknya menyimpan dan
// memberitahu — bukan membandingkan relationship lagi di tempat lain.
func (s *orderServiceImpl) resolveRidePassenger(ctx context.Context, userID string, req domain.CreateOrderRequest) (domain.RidePassengerDetails, bool, error) {
	details, err := domain.ValidateRideBookForOther(ridePassengerBookingInput(userID, req))
	if err != nil {
		return domain.RidePassengerDetails{}, false, err
	}
	bookedForOther := details.Relationship != domain.RidePassengerSelf

	// F6/F7: batas siapa yang boleh memesan bagi orang lain.
	//
	// Bukti verifikasi tidak perlu sistem baru: auth-service sudah mencatat setiap
	// OTP di customer_otp_challenges, dan baris yang `used_at`-nya terisi untuk
	// purpose registration_phone berarti orang itu benar-benar memasukkan kode
	// yang dikirim ke nomornya. Itu bukti penguasaan nomor, bukan klaim.
	//
	// Gerbang hanya DINYALAKAN bila pembaca bukti benar-benar ter-wire. Gerbang
	// yang menyala tanpa sumber bukti akan menolak semua pemesanan bagi orang
	// lain, dan itu bukan perlindungan melainkan pemadaman.
	gatePolicy := domain.DefaultRideBookForOtherGatePolicy()
	gatePolicy.RequireVerifiedBooker = s.bookerVerification != nil

	var gateEvidence domain.PassengerBadgeEvidence
	if bookedForOther && s.bookerVerification != nil {
		verifiedAt, verifyErr := s.bookerVerification.BookerPhoneVerifiedAt(ctx, userID)
		if verifyErr != nil {
			// Gangguan membaca bukti TIDAK BOLEH berubah menjadi "lolos" maupun
			// "tidak terverifikasi". Meloloskan berarti gerbang bisa ditembus saat
			// database tersendat; menuduh pemesan tidak terverifikasi berarti
			// menghukum orang yang mungkin sudah verifikasi. Keduanya salah, jadi
			// permintaan ditolak dengan alasan yang jelas dan bisa dicoba lagi.
			slog.Error("ride_book_for_other_verification_unavailable",
				"order_booked_for_other", true, "error", verifyErr)
			return domain.RidePassengerDetails{}, false, fmt.Errorf(
				"%w: bukti verifikasi pemesan tidak dapat dibaca", domain.ErrBookerVerificationUnavailable)
		}
		gateEvidence.PhoneVerifiedAt = verifiedAt
	}

	gateDecision, gateErr := domain.EvaluateRideBookForOtherGate(bookedForOther, gateEvidence, gatePolicy, time.Now())
	if gateErr != nil {
		return domain.RidePassengerDetails{}, false, gateErr
	}
	if !gateDecision.Allowed {
		return domain.RidePassengerDetails{}, false, fmt.Errorf(
			"%w: %s", domain.ErrRideBookForOtherNotVerified, gateDecision.Reason)
	}
	// Dicatat hanya ketika gerbang menyala: pada keadaan sekarang setiap attempt
	// akan mencetak baris ini, dan log yang selalu berbunyi akan diabaikan orang.
	if gateDecision.Enforced || bookedForOther {
		slog.Info("ride_book_for_other_gate",
			"order_booked_for_other", bookedForOther,
			"enforced", gateDecision.Enforced,
			"reason", gateDecision.Reason)
	}

	return details, bookedForOther, nil
}

// persistRidePassenger menyimpan data penumpang setelah order tersimpan, lalu
// memberi tahu penumpang.
//
// Urutannya disengaja: baris order harus ada lebih dulu karena tabel penumpang
// mereferensikannya. Pemberitahuan dilakukan setelah penyimpanan, dan hasilnya
// dicatat — penumpang yang sudah diberi tahu tidak perlu dikirimi pesan yang sama
// pada replay.
//
// Nama dan nomor telepon TIDAK PERNAH masuk log. Yang dicatat hanya order id dan
// hubungan, karena keduanya bukan data pribadi dan cukup untuk menelusuri
// masalah.
func (s *orderServiceImpl) persistRidePassenger(ctx context.Context, userID, orderID string, details domain.RidePassengerDetails) error {
	if s.bookedPassengerRepo == nil {
		// Wiring yang belum lengkap tidak boleh diam-diam menerima pesanan untuk
		// orang lain lalu menyimpannya tanpa jejak. Gagal di sini membuat masalah
		// terlihat saat deploy, bukan saat driver sudah di jalan.
		return fmt.Errorf("penyimpanan data penumpang belum tersedia")
	}

	booked := domain.RideBookedPassenger{
		OrderID:        orderID,
		BookedByID:     userID,
		Relationship:   details.Relationship,
		PassengerName:  details.Name,
		PassengerPhone: details.Phone,
		ConsentGiven:   true,
	}
	if err := s.bookedPassengerRepo.SaveRideBookedPassenger(ctx, booked); err != nil {
		return err
	}

	s.notifyBookedPassenger(ctx, orderID, details)
	return nil
}

// cancelRideOrderForPassengerFailure menandai order batal ketika data penumpang
// tidak bisa disimpan.
//
// Order TIDAK dihapus. Menghapusnya akan menghilangkan jejak transaksi yang
// mungkin sudah tercatat di ledger atau sudah di-quote ke klien; membatalkannya
// membuat riwayat jujur (ada order, ada pembatalan, ada alasannya) dan tetap
// mencegah perjalanan berjalan tanpa nama penumpang.
func (s *orderServiceImpl) cancelRideOrderForPassengerFailure(ctx context.Context, orderID string) error {
	return s.orderRepo.UpdateStatus(ctx, orderID, domain.StatusCancelled)
}

// notifyBookedPassenger memberi tahu penumpang bahwa ada trip atas namanya.
//
// Non-fatal dan best-effort: kegagalan hanya dicatat. Penumpang tidak membuka
// aplikasi, jadi kanal yang tersedia adalah push ke device yang terdaftar untuk
// nomor itu — dan kalau tidak ada device, tidak ada yang bisa dikirim tanpa
// kredensial SMS milik pemilik. Yang penting di sini adalah jalur pengirimannya
// nyata dan bisa diuji, bukan bahwa setiap kasus berakhir dengan pesan terkirim.
func (s *orderServiceImpl) notifyBookedPassenger(ctx context.Context, orderID string, details domain.RidePassengerDetails) {
	if s.bookedPassengerNotifier == nil {
		slog.Info("ride_booked_passenger_notify_skipped",
			"order_id", orderID, "reason", "notifier not wired")
		return
	}
	if err := s.bookedPassengerNotifier.NotifyRideBookedForPassenger(ctx, orderID, details); err != nil {
		// Tanpa data penumpang di log: pesan error dari implementasi juga tidak
		// boleh memuat nomor. Lihat pushRideBookedPassengerNotifier.
		slog.Warn("ride_booked_passenger_notify_failed", "order_id", orderID, "error", err)
		return
	}
	if s.bookedPassengerRepo == nil {
		return
	}
	if err := s.bookedPassengerRepo.MarkRideBookedPassengerNotified(ctx, orderID); err != nil {
		slog.Warn("ride_booked_passenger_notify_mark_failed", "order_id", orderID, "error", err)
	}
}
