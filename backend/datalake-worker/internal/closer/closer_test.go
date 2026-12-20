package closer

import (
	"errors"
	"testing"
)

// fakeCloser memungkinkan kedua jalur diuji: sukses dan gagal.
type fakeCloser struct {
	err        error
	closeCalls int
}

func (f *fakeCloser) Close() error {
	f.closeCalls++
	return f.err
}

func TestLogClosesResource(t *testing.T) {
	res := &fakeCloser{}
	Log("test resource", res)

	if res.closeCalls != 1 {
		t.Fatalf("Close dipanggil %d kali, harus 1", res.closeCalls)
	}
}

// Jalur galat harus dijalankan test, bukan hanya ditulis. Inilah alasan paket
// ini ada: closure yang hanya tercakup pada jalur sukses akan menurunkan
// coverage di berkas yang tidak punya test, sehingga kegagalan penutupan tidak
// pernah terbukti tercatat.
func TestLogReportsErrorWithoutPanicking(t *testing.T) {
	res := &fakeCloser{err: errors.New("disk penuh")}

	// Tidak boleh panic: kegagalan menutup bukan alasan menghentikan proses.
	Log("test resource", res)

	if res.closeCalls != 1 {
		t.Fatalf("Close dipanggil %d kali, harus 1", res.closeCalls)
	}
}

// Nil harus aman: beberapa resource opsional (klien yang tidak dikonfigurasi)
// hadir sebagai nil, dan penutupannya tidak boleh menjatuhkan proses.
func TestLogIgnoresNil(t *testing.T) {
	Log("tidak ada resource", nil)
}
