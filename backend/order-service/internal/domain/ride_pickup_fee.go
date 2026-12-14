package domain

import (
	"errors"
	"fmt"
	"math"
)

// Biaya jemput yang dibayar penumpang.
//
// Ini BUKAN insentif jemput. Insentif (pickup_incentive_expense) adalah uang
// platform yang mengalir KE driver untuk menutup jarak jemput yang jauh; ia
// dibayar dari komisi dan promo budget, dan tidak pernah muncul di tarif
// penumpang. Yang dihitung di sini arahnya berlawanan: penumpang membayar jarak
// yang harus ditempuh driver untuk menjemputnya.
//
// Seluruh parameternya berasal dari konfigurasi admin. Tidak ada satu angka pun
// yang ditulis sebagai konstanta di berkas ini, karena tarif jemput adalah
// keputusan komersial yang akan berubah — dan mengubah kode untuk mengubah harga
// adalah cara paling umum sebuah tarif jadi tidak konsisten antar-versi.
//
// Aturan yang diminta pemilik: sampai batas gratis, penumpang tidak membayar
// apa pun; di atas itu dikenakan tarif per km secara penuh (km ke-1 = 1 tarif,
// km ke-2 = 2 tarif, dan seterusnya), sampai sebuah batas jarak, dan totalnya
// tidak pernah melebihi plafon.
//
//	jarak <= gratis_km            -> 0
//	jarak >  gratis_km            -> min(jarak_km * per_km, plafon, batas_km * per_km)
//
// Perhatikan bahwa jarak di atas batas tidak menambah biaya: batas jarak adalah
// pengaman komersial, bukan tangga tarif. Penumpang yang titik jemputnya 12 km
// tidak boleh ditagih 12 tarif hanya karena driver memutuskan mengambilnya.

var ErrRidePickupFeeInvalidInput = errors.New("invalid ride pickup fee input")

// RidePickupFeePolicy adalah konfigurasi biaya jemput yang dikelola admin.
type RidePickupFeePolicy struct {
	// FreeDistanceKM adalah jarak jemput yang ditanggung penumpang. Pada atau di
	// bawah nilai ini tidak ada biaya.
	FreeDistanceKM float64
	// PerKMIDR adalah tarif per kilometer jarak jemput.
	PerKMIDR int64
	// MaxDistanceKM membatasi jarak yang boleh ditagihkan. Di atasnya, biaya
	// berhenti bertambah.
	MaxDistanceKM float64
	// CeilingIDR adalah plafon mutlak per order. Ia ada terpisah dari
	// MaxDistanceKM karena operator bisa mengubah tarif per km tanpa ingin
	// memikirkan ulang plafon totalnya.
	CeilingIDR int64
	// PolicyVersion menandai versi konfigurasi yang dipakai, sehingga harga yang
	// ditagih pada satu order dapat ditelusuri ke aturan yang berlaku saat itu.
	PolicyVersion string
}

// Validate menolak konfigurasi yang tidak mungkin menghasilkan biaya yang masuk
// akal. Dipisahkan dari perhitungan supaya kesalahan konfigurasi muncul saat
// policy diterbitkan, bukan saat penumpang sedang memesan.
func (p RidePickupFeePolicy) Validate() error {
	if p.FreeDistanceKM < 0 {
		return fmt.Errorf("%w: jarak gratis tidak boleh negatif", ErrRidePickupFeeInvalidInput)
	}
	if p.PerKMIDR < 0 {
		return fmt.Errorf("%w: tarif per km tidak boleh negatif", ErrRidePickupFeeInvalidInput)
	}
	if p.MaxDistanceKM < 0 {
		return fmt.Errorf("%w: batas jarak tidak boleh negatif", ErrRidePickupFeeInvalidInput)
	}
	if p.CeilingIDR < 0 {
		return fmt.Errorf("%w: plafon tidak boleh negatif", ErrRidePickupFeeInvalidInput)
	}
	// Batas jarak di bawah jarak gratis berarti fitur ini tidak akan pernah
	// menagih apa pun; itu konfigurasi yang pasti salah, bukan cara mematikan
	// fitur (untuk mematikan, tarif per km disetel nol).
	if p.MaxDistanceKM > 0 && p.MaxDistanceKM < p.FreeDistanceKM {
		return fmt.Errorf("%w: batas jarak %.2f km di bawah jarak gratis %.2f km",
			ErrRidePickupFeeInvalidInput, p.MaxDistanceKM, p.FreeDistanceKM)
	}
	return nil
}

// RidePickupFee adalah hasil perhitungan untuk satu order.
type RidePickupFee struct {
	// PickupDistanceKM adalah jarak yang dipakai menghitung (sudah dipotong jarak
	// gratis dan dibatasi batas jarak).
	PickupDistanceKM float64
	// RawDistanceKM adalah jarak jemput apa adanya, disimpan supaya struk dan
	// audit bisa menjelaskan kenapa angkanya seperti itu.
	RawDistanceKM float64
	// AmountIDR adalah biaya yang dibebankan ke penumpang.
	AmountIDR int64
	// FreeApplied berarti jarak jemput masih di dalam batas gratis.
	FreeApplied bool
	// CappedByDistance berarti biaya berhenti karena batas jarak.
	CappedByDistance bool
	// CappedByCeiling berarti biaya berhenti karena plafon.
	CappedByCeiling bool
	PolicyVersion   string
}

// EvaluateRidePickupFee menghitung biaya jemput untuk satu jarak.
//
// Jarak negatif atau bukan bilangan hingga ditolak, bukan dianggap nol: keduanya
// menandakan data GPS yang rusak, dan diam-diam mengenakan nol pada data rusak
// akan menyembunyikan kerusakannya.
func EvaluateRidePickupFee(pickupDistanceKM float64, policy RidePickupFeePolicy) (RidePickupFee, error) {
	if err := policy.Validate(); err != nil {
		return RidePickupFee{}, err
	}
	if math.IsNaN(pickupDistanceKM) || math.IsInf(pickupDistanceKM, 0) {
		return RidePickupFee{}, fmt.Errorf("%w: jarak jemput bukan bilangan hingga", ErrRidePickupFeeInvalidInput)
	}
	if pickupDistanceKM < 0 {
		return RidePickupFee{}, fmt.Errorf("%w: jarak jemput tidak boleh negatif", ErrRidePickupFeeInvalidInput)
	}

	result := RidePickupFee{
		RawDistanceKM: pickupDistanceKM,
		PolicyVersion: policy.PolicyVersion,
	}

	if pickupDistanceKM <= policy.FreeDistanceKM {
		result.FreeApplied = true
		return result, nil
	}

	// Tarif dasar nol berarti fitur dimatikan secara sah: tidak ada biaya, dan
	// itu bukan kesalahan konfigurasi.
	if policy.PerKMIDR == 0 {
		result.FreeApplied = true
		return result, nil
	}

	billableKM := pickupDistanceKM
	if policy.MaxDistanceKM > 0 && billableKM > policy.MaxDistanceKM {
		billableKM = policy.MaxDistanceKM
		result.CappedByDistance = true
	}
	result.PickupDistanceKM = billableKM

	// Dihitung dalam rupiah integer: jarak dibulatkan ke atas ke km utuh supaya
	// penumpang tidak mendapat potongan karena pembulatan ke bawah pada jarak
	// yang nyata-nyata ditempuh. Pemilik meminta km-1 = 1 tarif, km-2 = 2 tarif,
	// jadi satuan yang ditagih adalah km utuh.
	wholeKM := int64(math.Ceil(billableKM))
	amount := wholeKM * policy.PerKMIDR

	if policy.CeilingIDR > 0 && amount > policy.CeilingIDR {
		amount = policy.CeilingIDR
		result.CappedByCeiling = true
	}
	result.AmountIDR = amount
	return result, nil
}
