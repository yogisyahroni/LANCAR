package domain

import (
	"errors"
	"fmt"
	"time"
)

// F5: kontrak tunggu yang dibeli penumpang di muka.
//
// Ini lapisan yang berbeda dari perhitungan biaya tunggu per menit di
// ride_waiting_fee.go. Mesin per menit menjawab "berapa biaya menunggu selama
// X detik". Kontrak menjawab pertanyaan yang lebih dulu: "berapa lama driver
// WAJIB menunggu, berapa yang dibayar penumpang untuk itu, dan apa yang terjadi
// kalau batasnya lewat".
//
// Keputusan pemilik 2026-12-14:
//
//	blok 10 menit = 3.000, 20 menit = 5.000, 30 menit = 7.000 (maksimum 30)
//	dibayar di MUKA oleh penumpang
//	lewat batas -> auto cancel
//	uang tunggu jadi milik driver, sisa fare kembali ke penumpang
//
// Bentuk ini menyelesaikan masalah yang membuat F5 tertahan: sebelumnya biaya
// tunggu muncul setelah perjalanan selesai, padahal penumpang sudah membayar
// lunas dari quote saat order dibuat, sehingga tidak ada jalur menagihnya dan
// mengkredit driver berarti mencetak uang tanpa sumber. Dengan dibayar di muka,
// sumbernya ada sejak awal.
//
// Blok harga tetap dipilih, bukan tangga pengganda, karena penumpang membeli
// KEPASTIAN: "saya pesan 20 menit, saya bayar 5.000". Harga yang meledak dua
// kali per blok membuat menit ke-11 terasa seperti denda, bukan jasa.

var ErrRideWaitingContractInvalidInput = errors.New("invalid ride waiting contract input")

// RideWaitingContractBlock adalah pilihan durasi yang boleh dibeli penumpang.
// Daftar tertutup, bukan angka bebas: penumpang membeli salah satu paket, dan
// paket yang tidak terdaftar tidak punya harga.
type RideWaitingContractBlock int

const (
	// RideWaitingBlockNone berarti penumpang tidak membeli kontrak tunggu, dan
	// driver tidak wajib menunggu lebih dari kedatangan. Ini nilai nol yang
	// disengaja: default berarti "tidak berjanji", bukan janji terpendek.
	RideWaitingBlockNone      RideWaitingContractBlock = 0
	RideWaitingBlockTenMin    RideWaitingContractBlock = 10
	RideWaitingBlockTwentyMin RideWaitingContractBlock = 20
	RideWaitingBlockThirtyMin RideWaitingContractBlock = 30
)

// RideWaitingContractMaxBlockMinutes adalah batas atas yang diputuskan pemilik.
// Di atas ini, menunggu berhenti menjadi jasa dan mulai menjadi penahanan.
const RideWaitingContractMaxBlockMinutes = 30

// RideWaitingContractPrice adalah harga satu blok pada satu versi konfigurasi.
type RideWaitingContractPrice struct {
	BlockMinutes int
	PriceIDR     int64
}

// RideWaitingContractPolicy adalah konfigurasi harga kontrak yang dikelola admin.
//
// Tidak ada satu angka pun di sini yang ditulis sebagai konstanta yang mengikat:
// harga awal 3.000/5.000/7.000 datang dari DefaultRideWaitingContractPolicy,
// yang dipakai untuk SEED, bukan untuk memaksa. Pemilik menyebutnya default dan
// wajib dapat diubah tanpa deploy.
type RideWaitingContractPolicy struct {
	Prices []RideWaitingContractPrice
	// GraceSeconds adalah kelonggaran setelah kontrak habis sebelum auto-cancel
	// dijalankan. Tanpa kelonggaran, penumpang yang tiba pada detik ke-601 dari
	// kontrak 10 menit akan kehilangan perjalanan karena selisih satu detik.
	GraceSeconds int
	// PolicyVersion menandai versi harga yang dipakai, sehingga tagihan dapat
	// ditelusuri ke aturan yang berlaku saat itu.
	PolicyVersion string
}

// DefaultRideWaitingContractPolicy adalah nilai SEED yang diputuskan pemilik.
//
// Ia sengaja tidak dipakai sebagai sumber kebenaran saat runtime: pemanggil wajib
// membacanya dari konfigurasi. Fungsinya hanya memberi titik awal yang sah saat
// konfigurasi belum pernah diterbitkan, dan memberi test angka yang jelas.
func DefaultRideWaitingContractPolicy() RideWaitingContractPolicy {
	return RideWaitingContractPolicy{
		Prices: []RideWaitingContractPrice{
			{BlockMinutes: 10, PriceIDR: 3_000},
			{BlockMinutes: 20, PriceIDR: 5_000},
			{BlockMinutes: 30, PriceIDR: 7_000},
		},
		GraceSeconds:  60,
		PolicyVersion: "ride-waiting-contract-v1",
	}
}

// Validate menolak konfigurasi yang tidak mungkin menghasilkan kontrak yang adil.
func (p RideWaitingContractPolicy) Validate() error {
	if len(p.Prices) == 0 {
		return fmt.Errorf("%w: daftar harga kontrak tunggu wajib diisi", ErrRideWaitingContractInvalidInput)
	}
	if p.GraceSeconds < 0 {
		return fmt.Errorf("%w: kelonggaran tidak boleh negatif", ErrRideWaitingContractInvalidInput)
	}
	if p.GraceSeconds > 3600 {
		return fmt.Errorf("%w: kelonggaran di atas satu jam berarti kontrak tidak berakhir", ErrRideWaitingContractInvalidInput)
	}
	seen := make(map[int]bool, len(p.Prices))
	for _, price := range p.Prices {
		if price.BlockMinutes <= 0 || price.BlockMinutes > RideWaitingContractMaxBlockMinutes {
			return fmt.Errorf("%w: blok %d menit di luar batas 1..%d",
				ErrRideWaitingContractInvalidInput, price.BlockMinutes, RideWaitingContractMaxBlockMinutes)
		}
		if seen[price.BlockMinutes] {
			return fmt.Errorf("%w: blok %d menit terdaftar dua kali dengan harga berbeda",
				ErrRideWaitingContractInvalidInput, price.BlockMinutes)
		}
		seen[price.BlockMinutes] = true
		if price.PriceIDR <= 0 {
			// Harga nol berarti kontrak gratis, dan itu bukan cara mematikan fitur
			// — untuk mematikan, penumpang tidak memilih blok sama sekali.
			return fmt.Errorf("%w: harga blok %d menit harus positif", ErrRideWaitingContractInvalidInput, price.BlockMinutes)
		}
	}
	return nil
}

// PriceForBlock mengembalikan harga satu blok sesuai konfigurasi.
func (p RideWaitingContractPolicy) PriceForBlock(block RideWaitingContractBlock) (int64, error) {
	if err := p.Validate(); err != nil {
		return 0, err
	}
	for _, price := range p.Prices {
		if price.BlockMinutes == int(block) {
			return price.PriceIDR, nil
		}
	}
	return 0, fmt.Errorf("%w: blok %d menit tidak ditawarkan", ErrRideWaitingContractInvalidInput, int(block))
}

// RideWaitingContract adalah kontrak yang sudah dibeli dan siap disimpan.
type RideWaitingContract struct {
	BlockMinutes  int
	PrepaidIDR    int64
	PolicyVersion string
}

// PurchaseRideWaitingContract memvalidasi pilihan blok dan mengembalikan nominal
// yang harus dibayar penumpang di muka.
func PurchaseRideWaitingContract(block RideWaitingContractBlock, policy RideWaitingContractPolicy) (RideWaitingContract, error) {
	if block == RideWaitingBlockNone {
		return RideWaitingContract{}, fmt.Errorf(
			"%w: blok tunggu wajib dipilih; gunakan jalur tanpa kontrak bila tidak ingin menunggu",
			ErrRideWaitingContractInvalidInput)
	}
	if int(block) > RideWaitingContractMaxBlockMinutes {
		return RideWaitingContract{}, fmt.Errorf(
			"%w: blok %d menit melebihi maksimum %d menit",
			ErrRideWaitingContractInvalidInput, int(block), RideWaitingContractMaxBlockMinutes)
	}
	price, err := policy.PriceForBlock(block)
	if err != nil {
		return RideWaitingContract{}, err
	}
	return RideWaitingContract{
		BlockMinutes:  int(block),
		PrepaidIDR:    price,
		PolicyVersion: policy.PolicyVersion,
	}, nil
}

// RideWaitingContractTiming adalah keadaan kontrak pada satu titik waktu.
type RideWaitingContractTiming struct {
	// ContractEndsAt adalah saat kewajiban menunggu berakhir. Nol bila kontrak
	// belum berjalan, yaitu sebelum driver benar-benar tiba.
	ContractEndsAt time.Time
	// EscalationAt adalah saat driver boleh membatalkan karena penumpang tidak
	// datang, yaitu akhir kontrak ditambah kelonggaran.
	EscalationAt time.Time
	// Started menandakan jam kontrak sudah berjalan.
	Started bool
	// Running menandakan sekarang masih di dalam kewajiban menunggu.
	Running bool
	// Expired menandakan kontrak sudah lewat beserta kelonggarannya.
	Expired bool
	// RemainingSeconds adalah sisa waktu menunggu; nol bila sudah tidak berjalan.
	RemainingSeconds int64
}

// EvaluateRideWaitingContractTiming menghitung jam kontrak dari saat driver tiba.
//
// Jam kontrak TIDAK dimulai saat pembayaran, dan itu keputusan yang disengaja:
// kalau dihitung sejak pembayaran, penumpang membayar untuk waktu driver masih
// menuju lokasi, dan driver yang tersesat akan memakan kontrak penumpang.
//
// driverArrivedAt yang kosong berarti kontrak belum berjalan sama sekali — bukan
// kontrak yang sudah habis. Membedakan keduanya penting: yang pertama tidak
// memicu pembatalan, yang kedua memicu.
func EvaluateRideWaitingContractTiming(contract RideWaitingContract, driverArrivedAt time.Time, graceSeconds int, now time.Time) (RideWaitingContractTiming, error) {
	if contract.BlockMinutes <= 0 || contract.BlockMinutes > RideWaitingContractMaxBlockMinutes {
		return RideWaitingContractTiming{}, fmt.Errorf(
			"%w: blok %d menit di luar batas", ErrRideWaitingContractInvalidInput, contract.BlockMinutes)
	}
	if graceSeconds < 0 {
		return RideWaitingContractTiming{}, fmt.Errorf("%w: kelonggaran tidak boleh negatif", ErrRideWaitingContractInvalidInput)
	}
	if now.IsZero() {
		return RideWaitingContractTiming{}, fmt.Errorf("%w: waktu acuan wajib diisi", ErrRideWaitingContractInvalidInput)
	}
	if driverArrivedAt.IsZero() {
		// Driver belum tiba: kontrak belum mulai, dan karena itu belum ada
		// kewajiban menunggu maupun hak membatalkan.
		return RideWaitingContractTiming{}, nil
	}
	if driverArrivedAt.After(now) {
		// Kedatangan bertanggal masa depan adalah data rusak atau jam yang diubah.
		// Menerimanya akan memberi driver kontrak yang belum dimulai selamanya.
		return RideWaitingContractTiming{}, fmt.Errorf(
			"%w: waktu kedatangan driver berada di masa depan", ErrRideWaitingContractInvalidInput)
	}

	endsAt := driverArrivedAt.Add(time.Duration(contract.BlockMinutes) * time.Minute)
	escalationAt := endsAt.Add(time.Duration(graceSeconds) * time.Second)

	timing := RideWaitingContractTiming{
		ContractEndsAt: endsAt,
		EscalationAt:   escalationAt,
		Started:        true,
	}
	if now.Before(endsAt) {
		timing.Running = true
		timing.RemainingSeconds = int64(endsAt.Sub(now).Seconds())
		return timing, nil
	}
	// Lewat akhir kontrak: kewajiban menunggu berhenti. Pembatalan baru boleh
	// setelah kelonggaran, supaya penumpang yang tiba pada detik terakhir tidak
	// kehilangan perjalanan karena selisih sepersekian detik.
	timing.Expired = !now.Before(escalationAt)
	return timing, nil
}

// RideWaitingCancelOutcome adalah pembagian uang saat kontrak berakhir dengan
// penumpang tidak datang.
type RideWaitingCancelOutcome struct {
	// DriverWaitingIDR adalah uang tunggu yang menjadi milik driver.
	DriverWaitingIDR int64
	// CustomerRefundIDR adalah sisa yang kembali ke penumpang.
	CustomerRefundIDR int64
	// TotalIDR adalah jumlah keduanya, dan wajib sama dengan uang yang sudah
	// dibayar penumpang.
	TotalIDR int64
}

// SettleRideWaitingCancelContract membagi uang saat auto-cancel.
//
// Invariannya satu: uang yang dibayar penumpang di muka tidak boleh hilang dan
// tidak boleh muncul dua kali. Karena itu fungsinya mengembalikan pembagian yang
// jumlahnya PERSIS sama dengan yang dibayar, bukan dua angka terpisah yang
// kebenarannya diserahkan ke pemanggil.
//
// farePrepaidIDR adalah bagian fare yang sudah dibayar penumpang di muka untuk
// perjalanan itu sendiri. Saat perjalanan tidak terjadi, seluruhnya kembali.
func SettleRideWaitingCancelContract(contract RideWaitingContract, farePrepaidIDR int64) (RideWaitingCancelOutcome, error) {
	if contract.PrepaidIDR < 0 {
		return RideWaitingCancelOutcome{}, fmt.Errorf("%w: biaya tunggu yang dibayar tidak boleh negatif", ErrRideWaitingContractInvalidInput)
	}
	if farePrepaidIDR < 0 {
		return RideWaitingCancelOutcome{}, fmt.Errorf("%w: fare yang dibayar tidak boleh negatif", ErrRideWaitingContractInvalidInput)
	}
	outcome := RideWaitingCancelOutcome{
		DriverWaitingIDR:  contract.PrepaidIDR,
		CustomerRefundIDR: farePrepaidIDR,
	}
	outcome.TotalIDR = outcome.DriverWaitingIDR + outcome.CustomerRefundIDR
	return outcome, nil
}

// RideWaitingContractCompletedOutcome adalah pembagian uang saat perjalanan tetap
// berjalan setelah penumpang datang di dalam kontrak.
type RideWaitingContractCompletedOutcome struct {
	// DriverWaitingIDR adalah uang tunggu milik driver. Blok dibeli utuh, bukan
	// diprorata: penumpang membeli KEPASTIAN, bukan membeli menit.
	DriverWaitingIDR int64
	// FareChargedIDR adalah fare yang ditagihkan untuk perjalanan.
	FareChargedIDR int64
	// CustomerRefundIDR adalah kelebihan bayar yang dikembalikan. Nol pada
	// jalur normal, bukan negatif.
	CustomerRefundIDR int64
}

// SettleRideWaitingContractCompleted membagi uang saat penumpang datang dan
// perjalanan berjalan.
//
// Blok dianggap terpakai penuh walaupun penumpang datang di menit pertama. Itu
// keputusan pemilik dan alasannya masuk akal: penumpang membeli jaminan driver
// bersedia menunggu selama itu, bukan menyewa menit. Kalau diprorata, driver
// yang sepi akan mendapat lebih sedikit justru karena penumpangnya cepat, dan
// tidak ada yang mau menunggu kalau begitu.
func SettleRideWaitingContractCompleted(contract RideWaitingContract, fareChargedIDR int64) (RideWaitingContractCompletedOutcome, error) {
	if contract.PrepaidIDR < 0 {
		return RideWaitingContractCompletedOutcome{}, fmt.Errorf("%w: biaya tunggu tidak boleh negatif", ErrRideWaitingContractInvalidInput)
	}
	if fareChargedIDR < 0 {
		return RideWaitingContractCompletedOutcome{}, fmt.Errorf("%w: fare yang ditagih tidak boleh negatif", ErrRideWaitingContractInvalidInput)
	}
	return RideWaitingContractCompletedOutcome{
		DriverWaitingIDR:  contract.PrepaidIDR,
		FareChargedIDR:    fareChargedIDR,
		CustomerRefundIDR: 0,
	}, nil
}
