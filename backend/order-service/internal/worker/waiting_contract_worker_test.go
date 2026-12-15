package worker

import (
	"context"
	"errors"
	"testing"
)

// F5: sapuan auto-cancel menulis baris refund 'pending' di dalam transaksi
// pembatalan. Tanpa pemanggilan pemroses, baris itu hanya diam di database dan
// uang penumpang tidak pernah kembali — pembatalannya benar, tetapi refundnya
// tidak pernah terjadi.
//
// Test ini menjaga dua hal: pemroses benar-benar dipanggil, dan kegagalannya
// TIDAK menggagalkan pembatalan yang sudah commit.

type recordingRefundProcessor struct {
	calls int
	err   error
}

func (r *recordingRefundProcessor) ProcessPendingRefunds(context.Context) error {
	r.calls++
	return r.err
}

func TestWaitingContractWorkerInvokesRefundProcessor(t *testing.T) {
	recorder := &recordingRefundProcessor{}
	worker := NewWaitingContractWorker(nil, nil)
	worker.SetRefundProcessor(recorder)

	worker.processRefunds(context.Background())

	if recorder.calls != 1 {
		t.Fatalf("pemroses refund dipanggil %d kali, mau 1", recorder.calls)
	}
}

func TestWaitingContractWorkerSurvivesRefundProcessorFailure(t *testing.T) {
	// Gateway bisa gagal. Pembatalan sudah commit dan sah, jadi kegagalan refund
	// hanya dicatat dan dicoba lagi pada putaran berikutnya — bukan membatalkan
	// pembatalan, dan bukan panic.
	recorder := &recordingRefundProcessor{err: errors.New("payment-service tidak tersedia")}
	worker := NewWaitingContractWorker(nil, nil)
	worker.SetRefundProcessor(recorder)

	worker.processRefunds(context.Background())

	if recorder.calls != 1 {
		t.Fatalf("pemroses refund dipanggil %d kali, mau 1", recorder.calls)
	}
}

func TestWaitingContractWorkerWithoutRefundProcessorIsSafe(t *testing.T) {
	// Wiring lama (tanpa pemroses) tidak boleh panic; sapuan tetap berjalan dan
	// refund diproses kemudian.
	worker := NewWaitingContractWorker(nil, nil)
	worker.processRefunds(context.Background())
}
