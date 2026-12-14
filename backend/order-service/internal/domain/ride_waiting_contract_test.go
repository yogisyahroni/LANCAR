package domain

import (
	"errors"
	"testing"
	"time"
)

// F5 kontrak tunggu. Yang diuji di sini adalah hal-hal yang, kalau salah, akan
// terlihat wajar di layar tetapi merugikan salah satu pihak: harga blok, kapan
// jam mulai, kapan pembatalan sah, dan pembagian uang yang tidak boleh
// menghilangkan atau menggandakan sepeser pun.

func contractPolicy() RideWaitingContractPolicy {
	return DefaultRideWaitingContractPolicy()
}

func contractArrivedAt() time.Time {
	return time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
}

func TestWaitingContractOffersTheThreeOwnerBlocks(t *testing.T) {
	policy := contractPolicy()
	cases := []struct {
		block RideWaitingContractBlock
		want  int64
	}{
		{RideWaitingBlockTenMin, 3_000},
		{RideWaitingBlockTwentyMin, 5_000},
		{RideWaitingBlockThirtyMin, 7_000},
	}
	for _, tc := range cases {
		got, err := PurchaseRideWaitingContract(tc.block, policy)
		if err != nil {
			t.Fatalf("blok %d menit ditolak: %v", int(tc.block), err)
		}
		if got.PrepaidIDR != tc.want {
			t.Fatalf("blok %d menit berharga %d, mau %d", int(tc.block), got.PrepaidIDR, tc.want)
		}
		if got.BlockMinutes != int(tc.block) {
			t.Fatalf("blok tersimpan %d, mau %d", got.BlockMinutes, int(tc.block))
		}
		if got.PolicyVersion == "" {
			t.Fatal("versi policy wajib ikut tersimpan untuk penelusuran")
		}
	}
}

func TestWaitingContractRequiresAnExplicitBlock(t *testing.T) {
	// Nilai nol berarti "tidak berjanji". Kalau nol diterima sebagai pembelian,
	// penumpang bisa tidak membayar tetapi tetap menuntut driver menunggu.
	if _, err := PurchaseRideWaitingContract(RideWaitingBlockNone, contractPolicy()); !errors.Is(err, ErrRideWaitingContractInvalidInput) {
		t.Fatalf("blok kosong diterima sebagai pembelian: %v", err)
	}
}

func TestWaitingContractRefusesBlocksBeyondTheMaximum(t *testing.T) {
	for _, block := range []RideWaitingContractBlock{40, 60, 120} {
		if _, err := PurchaseRideWaitingContract(block, contractPolicy()); !errors.Is(err, ErrRideWaitingContractInvalidInput) {
			t.Fatalf("blok %d menit diterima melebihi maksimum %d", int(block), RideWaitingContractMaxBlockMinutes)
		}
	}
}

func TestWaitingContractRefusesBlockWithoutPrice(t *testing.T) {
	// Blok yang tidak ditawarkan tidak punya harga; menebak harga akan menagih
	// angka yang tidak pernah disetujui siapa pun.
	policy := contractPolicy()
	policy.Prices = []RideWaitingContractPrice{{BlockMinutes: 10, PriceIDR: 3_000}}
	if _, err := PurchaseRideWaitingContract(RideWaitingBlockTwentyMin, policy); !errors.Is(err, ErrRideWaitingContractInvalidInput) {
		t.Fatalf("blok tanpa harga diterima: %v", err)
	}
}

func TestWaitingContractPriceIsDynamicNotHardcoded(t *testing.T) {
	// Harga adalah konfigurasi admin. Mengubahnya tidak boleh berarti mengubah kode.
	policy := contractPolicy()
	policy.Prices = []RideWaitingContractPrice{{BlockMinutes: 20, PriceIDR: 12_500}}
	got, err := PurchaseRideWaitingContract(RideWaitingBlockTwentyMin, policy)
	if err != nil {
		t.Fatalf("harga hasil konfigurasi ditolak: %v", err)
	}
	if got.PrepaidIDR != 12_500 {
		t.Fatalf("harga = %d, mau 12500 dari konfigurasi", got.PrepaidIDR)
	}
}

func TestWaitingContractPolicyValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*RideWaitingContractPolicy)
	}{
		{"daftar harga kosong", func(p *RideWaitingContractPolicy) { p.Prices = nil }},
		{"harga nol", func(p *RideWaitingContractPolicy) { p.Prices[0].PriceIDR = 0 }},
		{"harga negatif", func(p *RideWaitingContractPolicy) { p.Prices[0].PriceIDR = -1 }},
		{"kelonggaran negatif", func(p *RideWaitingContractPolicy) { p.GraceSeconds = -1 }},
		{"kelonggaran sejam lebih", func(p *RideWaitingContractPolicy) { p.GraceSeconds = 3601 }},
		{"blok duplikat", func(p *RideWaitingContractPolicy) {
			p.Prices = append(p.Prices, RideWaitingContractPrice{BlockMinutes: 10, PriceIDR: 9_000})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := contractPolicy()
			tc.mutate(&p)
			if err := p.Validate(); !errors.Is(err, ErrRideWaitingContractInvalidInput) {
				t.Fatalf("konfigurasi %q diterima, mau ditolak", tc.name)
			}
		})
	}
	if err := contractPolicy().Validate(); err != nil {
		t.Fatalf("policy default harus sah: %v", err)
	}
}

// Jam kontrak dimulai saat driver TIBA, bukan saat pembayaran. Kalau dihitung
// sejak pembayaran, penumpang membayar untuk waktu driver masih menuju lokasi.
func TestWaitingContractClockStartsAtArrivalNotPayment(t *testing.T) {
	contract := RideWaitingContract{BlockMinutes: 10, PrepaidIDR: 3_000}
	timing, err := EvaluateRideWaitingContractTiming(contract, time.Time{}, 60, contractArrivedAt())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if timing.Started {
		t.Fatal("kontrak berjalan sebelum driver tiba")
	}
	if !timing.ContractEndsAt.IsZero() {
		t.Fatal("kontrak punya waktu berakhir sebelum driver tiba")
	}
	if timing.Expired {
		t.Fatal("kontrak dianggap habis padahal belum mulai; itu akan memicu pembatalan yang tidak sah")
	}
}

func TestWaitingContractRunsUntilBlockEnds(t *testing.T) {
	contract := RideWaitingContract{BlockMinutes: 10, PrepaidIDR: 3_000}
	arrived := contractArrivedAt()
	cases := []struct {
		name      string
		now       time.Time
		running   bool
		expired   bool
		remaining int64
	}{
		{"tepat saat tiba", arrived, true, false, 600},
		{"menit kelima", arrived.Add(5 * time.Minute), true, false, 300},
		{"satu detik sebelum habis", arrived.Add(10*time.Minute - time.Second), true, false, 1},
		{"tepat habis, masih kelonggaran", arrived.Add(10 * time.Minute), false, false, 0},
		{"di dalam kelonggaran", arrived.Add(10*time.Minute + 30*time.Second), false, false, 0},
		{"tepat setelah kelonggaran", arrived.Add(10*time.Minute + 60*time.Second), false, true, 0},
		{"jauh lewat", arrived.Add(20 * time.Minute), false, true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			timing, err := EvaluateRideWaitingContractTiming(contract, arrived, 60, tc.now)
			if err != nil {
				t.Fatalf("evaluate: %v", err)
			}
			if timing.Running != tc.running {
				t.Fatalf("running = %v, mau %v pada %s", timing.Running, tc.running, tc.name)
			}
			if timing.Expired != tc.expired {
				t.Fatalf("expired = %v, mau %v pada %s", timing.Expired, tc.expired, tc.name)
			}
			if timing.RemainingSeconds != tc.remaining {
				t.Fatalf("sisa = %d detik, mau %d pada %s", timing.RemainingSeconds, tc.remaining, tc.name)
			}
		})
	}
}

func TestWaitingContractGracePreventsSecondLevelCancellation(t *testing.T) {
	// Tanpa kelonggaran, penumpang yang tiba pada detik ke-601 dari kontrak 600
	// detik kehilangan perjalanan karena selisih satu detik.
	contract := RideWaitingContract{BlockMinutes: 10, PrepaidIDR: 3_000}
	arrived := contractArrivedAt()

	atEnd, err := EvaluateRideWaitingContractTiming(contract, arrived, 60, arrived.Add(10*time.Minute))
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if atEnd.Expired {
		t.Fatal("pembatalan terpicu tepat saat kontrak habis, kelonggaran diabaikan")
	}

	afterGrace, err := EvaluateRideWaitingContractTiming(contract, arrived, 60, arrived.Add(10*time.Minute+61*time.Second))
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !afterGrace.Expired {
		t.Fatal("pembatalan tidak terpicu setelah kelonggaran lewat")
	}
}

func TestWaitingContractRefusesFutureArrival(t *testing.T) {
	// Kedatangan bertanggal masa depan adalah data rusak atau jam yang diubah.
	// Menerimanya memberi driver kontrak yang belum dimulai selamanya.
	contract := RideWaitingContract{BlockMinutes: 10, PrepaidIDR: 3_000}
	future := contractArrivedAt().Add(time.Hour)
	if _, err := EvaluateRideWaitingContractTiming(contract, future, 60, contractArrivedAt()); !errors.Is(err, ErrRideWaitingContractInvalidInput) {
		t.Fatalf("kedatangan masa depan diterima: %v", err)
	}
}

// Invarian uang: yang dibayar penumpang di muka tidak boleh hilang dan tidak
// boleh muncul dua kali. Pembagian harus berjumlah PERSIS sama dengan yang dibayar.
func TestWaitingContractCancelSplitNeverLosesMoney(t *testing.T) {
	contract := RideWaitingContract{BlockMinutes: 20, PrepaidIDR: 5_000}
	const farePrepaid = 13_260

	outcome, err := SettleRideWaitingCancelContract(contract, farePrepaid)
	if err != nil {
		t.Fatalf("settle: %v", err)
	}
	if outcome.DriverWaitingIDR != 5_000 {
		t.Fatalf("driver menerima %d, mau 5000 (uang tunggu penuh)", outcome.DriverWaitingIDR)
	}
	if outcome.CustomerRefundIDR != farePrepaid {
		t.Fatalf("penumpang dikembalikan %d, mau %d (fare penuh)", outcome.CustomerRefundIDR, farePrepaid)
	}
	if outcome.TotalIDR != contract.PrepaidIDR+farePrepaid {
		t.Fatalf("total %d, mau %d — uang hilang atau berlebih",
			outcome.TotalIDR, contract.PrepaidIDR+farePrepaid)
	}
}

func TestWaitingContractCancelRefusesNegativeAmounts(t *testing.T) {
	contract := RideWaitingContract{BlockMinutes: 10, PrepaidIDR: -1}
	if _, err := SettleRideWaitingCancelContract(contract, 1000); !errors.Is(err, ErrRideWaitingContractInvalidInput) {
		t.Fatalf("biaya tunggu negatif diterima: %v", err)
	}
	ok := RideWaitingContract{BlockMinutes: 10, PrepaidIDR: 3_000}
	if _, err := SettleRideWaitingCancelContract(ok, -1); !errors.Is(err, ErrRideWaitingContractInvalidInput) {
		t.Fatalf("fare negatif diterima: %v", err)
	}
}

// Blok dibeli utuh, bukan diprorata: penumpang membeli jaminan, bukan menyewa menit.
func TestWaitingContractCompletedKeepsTheWholeBlock(t *testing.T) {
	contract := RideWaitingContract{BlockMinutes: 30, PrepaidIDR: 7_000}
	outcome, err := SettleRideWaitingContractCompleted(contract, 20_000)
	if err != nil {
		t.Fatalf("settle: %v", err)
	}
	if outcome.DriverWaitingIDR != 7_000 {
		t.Fatalf("driver menerima %d, mau 7000 penuh walau penumpang datang cepat", outcome.DriverWaitingIDR)
	}
	if outcome.FareChargedIDR != 20_000 {
		t.Fatalf("fare ditagih %d, mau 20000", outcome.FareChargedIDR)
	}
	if outcome.CustomerRefundIDR != 0 {
		t.Fatalf("ada pengembalian %d pada jalur normal, mau 0", outcome.CustomerRefundIDR)
	}
}

func TestWaitingContractCompletedRefusesNegativeFare(t *testing.T) {
	contract := RideWaitingContract{BlockMinutes: 10, PrepaidIDR: 3_000}
	if _, err := SettleRideWaitingContractCompleted(contract, -1); !errors.Is(err, ErrRideWaitingContractInvalidInput) {
		t.Fatalf("fare negatif diterima: %v", err)
	}
}
