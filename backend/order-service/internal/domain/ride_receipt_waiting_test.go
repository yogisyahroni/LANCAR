package domain_test

import (
	"testing"

	"tembus/order-service/internal/domain"
)

// F5 pada struk: biaya tunggu harus terlihat sebagai baris sah, dan berada DI
// DALAM total yang dibayar penumpang.
//
// Ini berbeda dari biaya jemput (F9). Biaya jemput belum ditagih sehingga hanya
// ditampilkan; biaya tunggu sudah dibayar di muka dan sudah dikreditkan ke driver
// saat settle. Menaruhnya di luar total akan membuat struk menyembunyikan uang
// yang benar-benar berpindah, dan penumpang melihat total yang lebih kecil dari
// yang ia bayar.

func TestRideReceiptShowsWaitingFeeInsideTheTotal(t *testing.T) {
	// fare 30.000, komisi 2.400, blok tunggu 20 menit 5.000.
	// Driver menerima (30.000 + 5.000) - 2.400 = 32.600.
	receipt, err := domain.BuildRideReceipt("order-wait-1", 30_000, 2_400, 32_600, 0, 0, 5_000, 20, true)
	if err != nil {
		t.Fatalf("struk dengan biaya tunggu: %v", err)
	}

	if receipt.WaitingFeeIDR != 5_000 {
		t.Fatalf("biaya tunggu = %d, mau 5000", receipt.WaitingFeeIDR)
	}
	if !receipt.WaitingFeeCharged {
		t.Fatal("biaya tunggu harus ditandai SUDAH ditagih, bukan display-only")
	}
	if receipt.WaitingBlockMinutes != 20 {
		t.Fatalf("blok = %d menit, mau 20 supaya struk dapat menjelaskan durasinya",
			receipt.WaitingBlockMinutes)
	}

	// Total memuat biaya tunggu.
	if receipt.TotalChargedIDR != 35_000 {
		t.Fatalf("total = %d, mau 35000 (30.000 fare + 5.000 tunggu)", receipt.TotalChargedIDR)
	}
	// TransportFee mencakup fare + tunggu, karena keduanya biaya jasa transportasi.
	if receipt.TransportFeeIDR != 32_600 {
		t.Fatalf("transport fee = %d, mau 32600", receipt.TransportFeeIDR)
	}
	if receipt.DriverTotalCreditedIDR != 32_600 {
		t.Fatalf("driver menerima %d, mau 32600 (memuat uang tunggu)", receipt.DriverTotalCreditedIDR)
	}

	// Identitas yang dapat diperiksa penumpang di struk itu sendiri.
	if receipt.TransportFeeIDR+receipt.ApplicationFeeIDR != receipt.TotalChargedIDR {
		t.Fatalf("identitas struk pecah: %d + %d != %d",
			receipt.TransportFeeIDR, receipt.ApplicationFeeIDR, receipt.TotalChargedIDR)
	}
}

// Biaya jemput tetap display-only: belum ditagih, maka tidak boleh masuk total.
// Kalau ia masuk, penumpang akan melihat tagihan yang tidak pernah ia bayar.
func TestRideReceiptKeepsPickupFeeOutsideTheTotal(t *testing.T) {
	// fare 30.000, komisi 2.400, biaya jemput 1.000 (belum ditagih), tanpa tunggu.
	receipt, err := domain.BuildRideReceipt("order-pickup-1", 30_000, 2_400, 27_600, 0, 1_000, 0, 0, false)
	if err != nil {
		t.Fatalf("struk dengan biaya jemput: %v", err)
	}
	if receipt.PickupFeeIDR != 1_000 {
		t.Fatalf("biaya jemput = %d, mau 1000", receipt.PickupFeeIDR)
	}
	if receipt.PickupFeeCharged {
		t.Fatal("biaya jemput belum ditagih, penandanya harus false")
	}
	if receipt.TotalChargedIDR != 30_000 {
		t.Fatalf("total = %d, mau 30000 — biaya jemput yang belum ditagih tidak boleh masuk total",
			receipt.TotalChargedIDR)
	}
}

// Kedua biaya bisa muncul bersamaan dan harus dapat dibedakan.
func TestRideReceiptDistinguishesBothIncidentalFees(t *testing.T) {
	receipt, err := domain.BuildRideReceipt("order-both-1", 30_000, 2_400, 32_600, 0, 1_000, 5_000, 10, true)
	if err != nil {
		t.Fatalf("struk dengan biaya jemput dan tunggu: %v", err)
	}
	if receipt.PickupFeeIDR != 1_000 || receipt.PickupFeeCharged {
		t.Fatalf("biaya jemput salah: %d charged=%t", receipt.PickupFeeIDR, receipt.PickupFeeCharged)
	}
	if receipt.WaitingFeeIDR != 5_000 || !receipt.WaitingFeeCharged {
		t.Fatalf("biaya tunggu salah: %d charged=%t", receipt.WaitingFeeIDR, receipt.WaitingFeeCharged)
	}
	// Total hanya memuat yang benar-benar ditagih.
	if receipt.TotalChargedIDR != 35_000 {
		t.Fatalf("total = %d, mau 35000 (fare + tunggu saja)", receipt.TotalChargedIDR)
	}
}

// Biaya tunggu tanpa blok adalah data rusak: struk akan menagih menunggu tanpa
// dapat menjelaskan berapa lama penumpang membayar.
func TestRideReceiptRefusesWaitingFeeWithoutBlock(t *testing.T) {
	if _, err := domain.BuildRideReceipt("order-bad-1", 30_000, 2_400, 32_600, 0, 0, 5_000, 0, true); err == nil {
		t.Fatal("biaya tunggu tanpa blok diterima, mau ditolak")
	}
}

// Payout yang mengabaikan biaya tunggu ditolak, karena itu berarti driver tidak
// menerima uang yang sudah dibayar penumpang.
func TestRideReceiptRefusesPayoutThatOmitsWaitingFee(t *testing.T) {
	// Payout 27.600 (fare - komisi) padahal seharusnya 32.600.
	if _, err := domain.BuildRideReceipt("order-bad-2", 30_000, 2_400, 27_600, 0, 0, 5_000, 10, true); err == nil {
		t.Fatal("struk yang tidak membayar uang tunggu ke driver diterima, mau ditolak")
	}
}
