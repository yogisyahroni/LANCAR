package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// F5: memilih blok tunggu saat order dibuat.
//
// Yang dibuktikan di sini adalah hal yang menentukan apakah "dibayar di muka"
// benar-benar terjadi: nominal blok masuk ke tagihan yang dibayar penumpang, dan
// harga yang dipakai berasal dari konfigurasi admin, bukan dari angka klien atau
// dari konstanta di kode.

// waitingPolicyRepo hanya melayani CurrentPolicy; sisanya tidak dipakai jalur
// pembuatan order sehingga boleh mengembalikan nol.
type waitingPolicyRepo struct {
	policy *domain.RidePricingPolicy
	err    error
}

func (f *waitingPolicyRepo) CurrentPolicy(context.Context) (*domain.RidePricingPolicy, error) {
	return f.policy, f.err
}

func (f *waitingPolicyRepo) PublishPolicy(context.Context, domain.RidePricingPolicy, *uuid.UUID, string) (*domain.RidePricingPolicy, error) {
	return nil, nil
}

func (f *waitingPolicyRepo) TariffBand(context.Context, string, string, time.Time) (*domain.RideTariffBand, error) {
	return nil, nil
}

func (f *waitingPolicyRepo) UpsertTariffBand(context.Context, domain.RideTariffBand, *uuid.UUID, string) (*domain.RideTariffBand, error) {
	return nil, nil
}

func (f *waitingPolicyRepo) PromoBudget(context.Context, time.Time) (*domain.RidePromoBudget, error) {
	return nil, nil
}

func (f *waitingPolicyRepo) SetPromoBudget(context.Context, time.Time, int64, *uuid.UUID, string) (*domain.RidePromoBudget, error) {
	return nil, nil
}

func waitingPolicy(version int64, block10, block20, block30 int64) *domain.RidePricingPolicy {
	return &domain.RidePricingPolicy{
		Version:                     version,
		WaitingContractBlock10IDR:   block10,
		WaitingContractBlock20IDR:   block20,
		WaitingContractBlock30IDR:   block30,
		WaitingContractGraceSeconds: 60,
		CommissionRates: map[string]int{
			domain.RideVehicleMotor: 800,
			domain.RideVehicleCar:   1500,
		},
	}
}

// withWaitingPricing memasang pembaca policy pada service yang dirakit harness.
// Type assertion dipakai karena konstruktor mengembalikan antarmuka, sama seperti
// wiring produksi di cmd/api.
func withWaitingPricing(t *testing.T, svc domain.OrderService, repo domain.RidePricingRepository) {
	t.Helper()
	configurable, ok := svc.(interface {
		SetRidePricingRepository(domain.RidePricingRepository)
	})
	if !ok {
		t.Fatal("service tidak menerima SetRidePricingRepository; kontrak tunggu tidak dapat ditagih")
	}
	configurable.SetRidePricingRepository(repo)
}

func TestCreateOrderChargesWaitingBlockUpFront(t *testing.T) {
	estimate := rideEstimate("can_ride")
	orderRepo := &clOrderRepo{}
	svc := newQuoteValidationService(
		&quoteValidationRedisRepo{MockRedisRepo: &MockRedisRepo{}, estimate: estimate},
		orderRepo,
		&recordingKillSwitchFlags{},
	)
	withWaitingPricing(t, svc, &waitingPolicyRepo{
		policy: waitingPolicy(7, 3_000, 5_000, 7_000),
	})

	req := quoteValidationRequest(estimate)
	req.WaitingBlockMinutes = 20

	order, err := svc.CreateOrder(context.Background(), "customer-1", req)
	if err != nil {
		t.Fatalf("CreateOrder menolak blok tunggu yang sah: %v", err)
	}

	// Harga blok 20 menit adalah 5.000 dari konfigurasi admin.
	if order.WaitingPrepaidIDR != 5_000 {
		t.Fatalf("biaya tunggu tersimpan %d, mau 5000 dari konfigurasi", order.WaitingPrepaidIDR)
	}
	if order.WaitingBlockMinutes != 20 {
		t.Fatalf("blok tersimpan %d menit, mau 20", order.WaitingBlockMinutes)
	}
	if order.WaitingPolicyVersion != 7 {
		t.Fatalf("versi policy tersimpan %d, mau 7 (untuk penelusuran tarif)", order.WaitingPolicyVersion)
	}
	// Inti "dibayar di muka": nominal ikut di tagihan yang dibayar sekarang.
	if want := estimate.TotalPriceIDR + 5_000; order.TotalPriceIDR != want {
		t.Fatalf("total tagihan %d, mau %d (fare %d + blok tunggu 5000)",
			order.TotalPriceIDR, want, estimate.TotalPriceIDR)
	}
	if order.TotalPriceMinor != order.TotalPriceIDR {
		t.Fatalf("total minor %d tidak sama dengan total IDR %d", order.TotalPriceMinor, order.TotalPriceIDR)
	}
}

func TestCreateOrderRejectsWaitingBlockWithoutPrice(t *testing.T) {
	// Admin baru mengaktifkan blok 10 menit. Memilih 20 menit harus ditolak,
	// bukan diterima dengan harga nol: driver akan dijanjikan dibayar untuk
	// menunggu dari uang yang tidak pernah ditagih.
	estimate := rideEstimate("can_ride")
	orderRepo := &clOrderRepo{}
	svc := newQuoteValidationService(
		&quoteValidationRedisRepo{MockRedisRepo: &MockRedisRepo{}, estimate: estimate},
		orderRepo,
		&recordingKillSwitchFlags{},
	)
	withWaitingPricing(t, svc, &waitingPolicyRepo{
		policy: waitingPolicy(3, 3_000, 0, 0),
	})

	req := quoteValidationRequest(estimate)
	req.WaitingBlockMinutes = 20

	order, err := svc.CreateOrder(context.Background(), "customer-1", req)
	if err == nil {
		t.Fatalf("blok tanpa harga diterima: %+v", order)
	}
	if !errors.Is(err, domain.ErrRideWaitingContractInvalidInput) {
		t.Fatalf("error = %v, mau ErrRideWaitingContractInvalidInput", err)
	}
	if orderRepo.captured != nil {
		t.Fatalf("order tetap tersimpan padahal blok tunggu ditolak: %+v", orderRepo.captured)
	}
}

func TestCreateOrderRejectsWaitingBlockWithoutPricingConfig(t *testing.T) {
	// Service tanpa pembaca policy (mis. wiring lama) tidak boleh menerima blok
	// tunggu: nominalnya tidak diketahui, dan menebaknya berarti menagih angka
	// yang tidak pernah disetujui siapa pun.
	estimate := rideEstimate("can_ride")
	orderRepo := &clOrderRepo{}
	svc := newQuoteValidationService(
		&quoteValidationRedisRepo{MockRedisRepo: &MockRedisRepo{}, estimate: estimate},
		orderRepo,
		&recordingKillSwitchFlags{},
	)

	req := quoteValidationRequest(estimate)
	req.WaitingBlockMinutes = 10

	if _, err := svc.CreateOrder(context.Background(), "customer-1", req); err == nil {
		t.Fatal("blok tunggu diterima tanpa konfigurasi harga")
	}
	if orderRepo.captured != nil {
		t.Fatalf("order tersimpan tanpa harga blok tunggu: %+v", orderRepo.captured)
	}
}

func TestCreateOrderWithoutWaitingBlockIsUnchanged(t *testing.T) {
	// Jalur tanpa kontrak harus tetap persis seperti sebelumnya: tidak ada biaya,
	// tidak ada versi policy, dan total tidak bergeser.
	estimate := rideEstimate("can_ride")
	svc := newQuoteValidationService(
		&quoteValidationRedisRepo{MockRedisRepo: &MockRedisRepo{}, estimate: estimate},
		&clOrderRepo{},
		&recordingKillSwitchFlags{},
	)
	withWaitingPricing(t, svc, &waitingPolicyRepo{
		policy: waitingPolicy(7, 3_000, 5_000, 7_000),
	})

	order, err := svc.CreateOrder(context.Background(), "customer-1", quoteValidationRequest(estimate))
	if err != nil {
		t.Fatalf("CreateOrder error: %v", err)
	}
	if order.WaitingBlockMinutes != 0 || order.WaitingPrepaidIDR != 0 {
		t.Fatalf("order tanpa kontrak membawa biaya tunggu: blok=%d biaya=%d",
			order.WaitingBlockMinutes, order.WaitingPrepaidIDR)
	}
	if order.TotalPriceIDR != estimate.TotalPriceIDR {
		t.Fatalf("total bergeser dari %d menjadi %d tanpa kontrak tunggu",
			estimate.TotalPriceIDR, order.TotalPriceIDR)
	}
}
