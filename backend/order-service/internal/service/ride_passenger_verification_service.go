package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"tembus/order-service/internal/domain"
)

// F7: badge verifikasi penumpang untuk driver.
//
// Handler hanya memetakan hasil ke HTTP. Aturan siapa yang boleh melihat, ride
// mana yang sah, dan seberapa kuat bukti yang boleh ditampilkan ada di sini
// supaya bisa diuji tanpa server.
//
// Dua pembaca sempit, bukan domain.OrderRepository penuh: jalur ini hanya
// membaca satu order dan satu kolom bukti, dan seam yang sempit itulah yang
// membuat aturannya bisa diuji tanpa database.

// PassengerVerificationOrderReader adalah pembacaan order yang dilakukan jalur
// ini. domain.OrderRepository memenuhinya.
type PassengerVerificationOrderReader interface {
	GetByID(ctx context.Context, id string) (*domain.Order, error)
}

// PassengerPhoneVerifiedAtReader membaca waktu verifikasi telepon penumpang.
// Waktu nol berarti tidak ada bukti.
type PassengerPhoneVerifiedAtReader interface {
	PassengerPhoneVerifiedAt(ctx context.Context, userID string) (time.Time, error)
}

var (
	// ErrRidePassengerVerificationOrderNotFound berarti id order tidak ketemu.
	ErrRidePassengerVerificationOrderNotFound = errors.New("ride passenger verification: order not found")
	// ErrRidePassengerVerificationNotRide berarti order itu bukan perjalanan ride.
	ErrRidePassengerVerificationNotRide = errors.New("ride passenger verification: order is not a ride")
	// ErrRidePassengerVerificationNotAssignedCourier berarti pemanggil bukan
	// kurir yang ditugaskan pada perjalanan itu.
	ErrRidePassengerVerificationNotAssignedCourier = errors.New("ride passenger verification: caller is not the assigned courier")
)

// PassengerVerificationStatus adalah status tertutup yang dikirim ke klien.
type PassengerVerificationStatus string

const (
	PassengerVerificationUnverified    PassengerVerificationStatus = "UNVERIFIED"
	PassengerVerificationPhoneVerified PassengerVerificationStatus = "PHONE_VERIFIED"
	PassengerVerificationIDVerified    PassengerVerificationStatus = "ID_VERIFIED"
)

// PassengerVerification adalah jawaban untuk driver. Sengaja hanya status dan
// label: nama lengkap, NIK, dan tanggal lahir tidak pernah ikut.
type PassengerVerification struct {
	Status PassengerVerificationStatus
	Badge  string
}

// DefaultPassengerBadgePolicy adalah masa berlaku badge yang dipakai order-service.
//
// Angka ini kebijakan produk, bukan konfigurasi rahasia, jadi ditaruh sebagai
// konstanta alih-alih paket config baru. Telepon dipendekkan karena nomor daur
// ulang operator: setahun cukup untuk menyatakan "nomor ini masih dikuasai orang
// yang sama". Identitas dua tahun karena dokumen resmi jauh lebih jarang
// berpindah tangan. Kalau kebijakan berubah, ubah di sini dan naikkan versinya,
// supaya badge lama bisa ditelusuri terhadap aturan yang berlaku saat itu.
var DefaultPassengerBadgePolicy = domain.PassengerBadgePolicy{
	PhoneValidity:    365 * 24 * time.Hour,
	IdentityValidity: 730 * 24 * time.Hour,
	PolicyVersion:    "passenger-badge-v1",
}

// RidePassengerVerificationService menjawab badge satu penumpang untuk driver
// yang ditugaskan.
type RidePassengerVerificationService struct {
	orders          PassengerVerificationOrderReader
	phoneVerifiedAt PassengerPhoneVerifiedAtReader
	policy          domain.PassengerBadgePolicy
	now             func() time.Time
}

// NewRidePassengerVerificationService membangun service dengan policy default.
func NewRidePassengerVerificationService(orders PassengerVerificationOrderReader, phoneVerifiedAt PassengerPhoneVerifiedAtReader) *RidePassengerVerificationService {
	return &RidePassengerVerificationService{
		orders:          orders,
		phoneVerifiedAt: phoneVerifiedAt,
		policy:          DefaultPassengerBadgePolicy,
		now:             time.Now,
	}
}

// GetPassengerVerification mengotorisasi lalu mengevaluasi bukti.
//
// Driver diambil dari sesi, bukan dari body, dan order dari path. Otorisasi
// dijalankan sebelum aturan bukti: driver yang bukan kurir perjalanan itu tidak
// perlu tahu apakah penumpangnya terverifikasi atau tidak.
func (s *RidePassengerVerificationService) GetPassengerVerification(ctx context.Context, courierUserID, orderID string) (PassengerVerification, error) {
	order, err := s.orders.GetByID(ctx, orderID)
	if err != nil {
		return PassengerVerification{}, fmt.Errorf("%w: %v", ErrRidePassengerVerificationOrderNotFound, err)
	}
	if order == nil {
		return PassengerVerification{}, ErrRidePassengerVerificationOrderNotFound
	}
	if !domain.IsRideOrder(order) {
		return PassengerVerification{}, ErrRidePassengerVerificationNotRide
	}
	if !domain.OwnershipOf(order).IsAssignedCourier(courierUserID) {
		return PassengerVerification{}, ErrRidePassengerVerificationNotAssignedCourier
	}

	now := s.now()
	phoneVerifiedAt, err := s.phoneVerifiedAt.PassengerPhoneVerifiedAt(ctx, strings.TrimSpace(order.CustomerID))
	if err != nil {
		return PassengerVerification{}, fmt.Errorf("ride passenger verification: baca bukti telepon: %w", err)
	}

	// IdentityVerifiedAt sengaja tidak diisi: order-service tidak punya sumber
	// bukti dokumen untuk customer (KYC hanya ada di courier_profiles). Mengisi
	// level ID_VERIFIED tanpa bukti akan membuat badge berbohong.
	badge, err := domain.EvaluatePassengerBadge(domain.PassengerBadgeEvidence{
		PhoneVerifiedAt: phoneVerifiedAt,
	}, s.policy, now)
	if err != nil {
		return PassengerVerification{}, err
	}

	result := PassengerVerification{Status: PassengerVerificationUnverified}
	// Displayable dipakai sebagai gerbang, bukan hanya level: badge yang sudah
	// kedaluwarsa atau dicabut tidak boleh tampil sebagai klaim yang berlaku.
	if domain.PassengerBadgeIsDisplayable(badge, now) {
		result.Status = passengerVerificationStatusFor(badge.Level)
		result.Badge = domain.PassengerBadgeLabel(badge)
	}
	return result, nil
}

// passengerVerificationStatusFor memetakan level domain ke status API. Level
// yang tidak dikenal jatuh ke UNVERIFIED: menampilkan klaim yang tidak dimodelkan
// lebih berbahaya daripada tidak menampilkan apa pun.
func passengerVerificationStatusFor(level domain.PassengerBadgeLevel) PassengerVerificationStatus {
	switch level {
	case domain.PassengerBadgePhone:
		return PassengerVerificationPhoneVerified
	case domain.PassengerBadgeIdentity:
		return PassengerVerificationIDVerified
	default:
		return PassengerVerificationUnverified
	}
}
