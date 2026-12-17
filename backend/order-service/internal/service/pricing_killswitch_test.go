package service_test

import (
	"context"
	"errors"
	"testing"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/service"
)

// AUD-009 butir 4 — kill switch per vertikal harus menahan HARGA, bukan hanya
// pembuatan order.
//
// Sebelum perbaikan ini `IsKillSwitchActive` hanya dipanggil di jalur pembuatan
// order. Akibatnya, ketika operator mematikan sebuah layanan, penumpang masih
// bisa meminta estimasi harga untuk layanan itu dan melihat tarif yang berlaku —
// layanan yang dinyatakan mati tetap terlihat bisa dipesan sampai mereka gagal
// di langkah terakhir.
//
// Yang diuji: `Estimate` berhenti SEBELUM menghitung harga ketika switch aktif,
// dan memakai scope yang sama dengan pembuatan order (service code dari model,
// bukan nama model mentah).

// Kill switch aktif -> estimasi ditolak, bukan dihitung.
func TestEstimateHonoursKillSwitch(t *testing.T) {
	flags := &MockFlagReader{KillSwitchActive: true}
	svc := service.NewPricingService(
		&MockPricingRepo{Config: &domain.PricingConfig{}},
		&MockMapsRepo{},
		&MockRedisRepo{},
		flags,
		&MockConfigRepo{},
		nil,
		nil,
	)

	_, err := svc.EstimatePrice(context.Background(), &domain.PricingEstimateRequest{
		PickupLat:  -6.2,
		PickupLng:  106.8,
		DropoffLat: -6.3,
		DropoffLng: 106.9,
		Length:     10,
		Width:      10,
		Height:     10,
		Weight:     1,
		Models:     []string{"can_parcel"},
		Market:     "ID",
	})

	if err == nil {
		t.Fatal("estimasi dihitung padahal kill switch aktif; layanan yang dimatikan " +
			"tetap menampilkan harga dan tampak bisa dipesan")
	}
	if len(flags.KillSwitchCalls) == 0 {
		t.Fatal("IsKillSwitchActive tidak dipanggil di jalur pricing")
	}

	call := flags.KillSwitchCalls[0]
	if call.SwitchType != "new_order_gate" {
		t.Fatalf("switch type = %q, want new_order_gate (scope yang sama dengan pembuatan order)", call.SwitchType)
	}
	// Scope harus memakai kunci fitur, bukan nama model mentah: ride datang
	// sebagai `can_ride` sementara switch-nya terdaftar sebagai `ride_hailing`.
	want := domain.FeatureFlagKeyForModel("can_parcel")
	if call.ServiceCode != want {
		t.Fatalf("service code = %q, want %q", call.ServiceCode, want)
	}
	if call.MarketCode != "ID" {
		t.Fatalf("market code = %q, want ID", call.MarketCode)
	}
}

// Kill switch mati -> estimasi berjalan seperti biasa.
func TestEstimateProceedsWhenKillSwitchOff(t *testing.T) {
	flags := &MockFlagReader{KillSwitchActive: false}
	svc := service.NewPricingService(
		&MockPricingRepo{Config: &domain.PricingConfig{}},
		&MockMapsRepo{},
		&MockRedisRepo{},
		flags,
		&MockConfigRepo{},
		nil,
		nil,
	)

	if _, err := svc.EstimatePrice(context.Background(), &domain.PricingEstimateRequest{
		PickupLat:  -6.2,
		PickupLng:  106.8,
		DropoffLat: -6.3,
		DropoffLng: 106.9,
		Length:     10,
		Width:      10,
		Height:     10,
		Weight:     1,
		Models:     []string{"can_parcel"},
		Market:     "ID",
	}); err != nil {
		t.Fatalf("estimasi gagal padahal kill switch mati: %v", err)
	}
}

// Kegagalan membaca switch harus menutup layanan, bukan membukanya.
func TestEstimateFailsClosedWhenKillSwitchUnreadable(t *testing.T) {
	flags := &MockFlagReader{KillSwitchErr: errors.New("flag store unavailable")}
	svc := service.NewPricingService(
		&MockPricingRepo{Config: &domain.PricingConfig{}},
		&MockMapsRepo{},
		&MockRedisRepo{},
		flags,
		&MockConfigRepo{},
		nil,
		nil,
	)

	_, err := svc.EstimatePrice(context.Background(), &domain.PricingEstimateRequest{
		PickupLat:  -6.2,
		PickupLng:  106.8,
		DropoffLat: -6.3,
		DropoffLng: 106.9,
		Length:     10,
		Width:      10,
		Height:     10,
		Weight:     1,
		Models:     []string{"can_parcel"},
		Market:     "ID",
	})

	if err == nil {
		t.Fatal("estimasi dilanjutkan padahal status kill switch tidak dapat dibaca; " +
			"kegagalan membaca harus menutup layanan, bukan membukanya")
	}
}
