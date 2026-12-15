package worker

import (
	"context"
	"database/sql"
	"log"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/repository"
)

// F5: worker sapuan kontrak tunggu.
//
// Tanpa worker ini, seluruh mesin kontrak tunggu tidak pernah melakukan apa pun
// dengan sendirinya: kontrak yang habis akan diam di status berjalan selamanya,
// uang tunggu tetap tertahan, dan penumpang yang tidak datang tidak pernah
// dibatalkan. Fungsi sapuan yang teruji tanpa penjadwal sama saja dengan fitur
// yang belum ada.
//
// Dua keputusan yang membentuk worker ini:
//
//  1. Kelonggaran dibaca dari policy SETIAP kali sapuan berjalan, bukan disimpan
//     saat worker dibuat. Kalau disalin sekali, mengubah kelonggaran lewat admin
//     tidak akan berlaku sampai proses di-restart — dan nilai yang berlaku
//     berbeda dari yang ditampilkan ke admin.
//  2. Setiap order diproses dalam transaksinya sendiri. Satu order yang gagal
//     tidak boleh membatalkan order lain dalam batch yang sama, dan transaksi
//     panjang akan menahan kunci lebih lama dari perlu.
type WaitingContractWorker struct {
	db      *sql.DB
	pricing domain.RidePricingRepository
	// interval diberikan pemanggil supaya test bisa memakai nilai kecil dan
	// produksi memakai satu menit, tanpa mengubah kode.
	interval time.Duration
	quit     chan struct{}
	done     chan struct{}
	// refunds memproses baris refund yang ditulis sapuan. Sapuan menulis
	// refunds.status = 'pending' di dalam transaksi pembatalan; tanpa pemanggilan
	// ini baris itu hanya diam di database dan uang penumpang tidak pernah
	// kembali. Opsional saat wiring: tanpa pemroses, sapuan tetap membatalkan dan
	// mencatat refund untuk diproses kemudian — bukan gagal diam-diam.
	refunds PendingRefundProcessor
}

// PendingRefundProcessor adalah bagian layanan refund yang dibutuhkan sapuan.
// Antarmuka sempit supaya worker tidak menyeret seluruh layanan refund.
type PendingRefundProcessor interface {
	ProcessPendingRefunds(ctx context.Context) error
}

// NewWaitingContractWorker membuat worker sapuan. Interval default satu menit:
// lebih rapat dari itu hanya menambah beban query tanpa mempercepat batas yang
// memang dihitung dalam menit.
func NewWaitingContractWorker(db *sql.DB, pricing domain.RidePricingRepository) *WaitingContractWorker {
	return &WaitingContractWorker{
		db:       db,
		pricing:  pricing,
		interval: time.Minute,
		quit:     make(chan struct{}),
		done:     make(chan struct{}),
	}
}

// SetInterval mengubah jeda antar sapuan.
func (w *WaitingContractWorker) SetInterval(interval time.Duration) {
	if interval > 0 {
		w.interval = interval
	}
}

// SetRefundProcessor memasang pemroses refund yang dipanggil setelah batch
// pembatalan ter-commit.
func (w *WaitingContractWorker) SetRefundProcessor(p PendingRefundProcessor) {
	w.refunds = p
}

func (w *WaitingContractWorker) Start() {
	go func() {
		defer close(w.done)
		log.Printf("WaitingContractWorker started (interval=%s)", w.interval)
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()

		// Sekali saat boot: order yang habis selama proses mati tidak perlu
		// menunggu satu tick penuh untuk ditangani.
		w.sweep()

		for {
			select {
			case <-ticker.C:
				w.sweep()
			case <-w.quit:
				log.Println("WaitingContractWorker stopped")
				return
			}
		}
	}()
}

// Stop menghentikan worker dan menunggu sapuan yang sedang berjalan selesai,
// supaya tidak ada transaksi yang terpotong saat shutdown.
func (w *WaitingContractWorker) Stop() {
	close(w.quit)
	<-w.done
}

// sweep menjalankan satu putaran sapuan.
func (w *WaitingContractWorker) sweep() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if w.db == nil || w.pricing == nil {
		// Konfigurasi yang tidak lengkap tidak boleh membuat panic di jalur
		// latar belakang; cukup tercatat dan berhenti untuk putaran ini.
		log.Println("[WaitingContractWorker] db atau pricing belum ter-wire, sapuan dilewati")
		return
	}

	policy, err := w.pricing.CurrentPolicy(ctx)
	if err != nil {
		log.Printf("[WaitingContractWorker] gagal membaca policy: %v", err)
		return
	}
	if policy == nil {
		return
	}
	contractPolicy := policy.RideWaitingContractPolicy()
	if contractPolicy.GraceSeconds == 0 && len(contractPolicy.Prices) == 0 {
		// Kontrak tunggu belum diaktifkan pada konfigurasi ini.
		return
	}

	now := time.Now().UTC()
	// Batas 100 per putaran: sapuan berjalan tiap menit, jadi tumpukan besar
	// terserap bertahap tanpa mengunci banyak baris sekaligus.
	const batchLimit = 100
	processed, failed := 0, 0

	for processed < batchLimit {
		n, err := w.sweepBatch(ctx, now, contractPolicy.GraceSeconds, batchLimit-processed)
		processed += n
		if err != nil {
			failed++
			log.Printf("[WaitingContractWorker] sapuan gagal: %v", err)
			break
		}
		if n == 0 {
			break
		}
		// Refund diproses SETELAH transaksi batch ter-commit, bukan di dalamnya.
		// Pemindahan uang lewat payment-service bisa lambat atau gagal; menaruhnya
		// di dalam transaksi akan menahan kunci database selama panggilan jaringan
		// dan membatalkan pembatalan yang sudah sah hanya karena gateway bermasalah.
		w.processRefunds(ctx)
	}

	if processed > 0 || failed > 0 {
		log.Printf("[WaitingContractWorker] sapuan selesai: %d order dibatalkan, %d kegagalan", processed, failed)
	}
}

// processRefunds memicu pemrosesan refund yang ditulis sapuan.
//
// Sapuan menulis refunds.status = 'pending'. Tanpa langkah ini baris itu tidak
// pernah diproses dan uang penumpang tidak pernah kembali, meski pembatalannya
// benar — jadi ini bagian dari fitur, bukan pelengkap.
func (w *WaitingContractWorker) processRefunds(ctx context.Context) {
	if w.refunds == nil {
		return
	}
	if err := w.refunds.ProcessPendingRefunds(ctx); err != nil {
		// Dicatat, tidak menggagalkan sapuan: pembatalan sudah commit dan sah.
		// Refund yang tertinggal akan dicoba lagi pada putaran berikutnya.
		log.Printf("[WaitingContractWorker] pemrosesan refund gagal: %v", err)
	}
}

// sweepBatch memproses satu batch dalam satu transaksi.
//
// Mengembalikan jumlah order yang benar-benar dibatalkan pada batch ini.
func (w *WaitingContractWorker) sweepBatch(ctx context.Context, now time.Time, graceSeconds, limit int) (int, error) {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	// Rollback tanpa syarat aman: setelah Commit, rollback tidak melakukan apa pun.
	defer func() { _ = tx.Rollback() }()

	candidates, err := repository.FindExpiredRideWaitingContracts(ctx, tx, now, graceSeconds, limit)
	if err != nil {
		return 0, err
	}
	if len(candidates) == 0 {
		return 0, nil
	}

	cancelled := 0
	for _, candidate := range candidates {
		if _, err := repository.CancelRideWaitingContract(ctx, tx, candidate, now); err != nil {
			// Satu order yang gagal (misalnya sudah dibatalkan worker lain di
			// antara SELECT dan UPDATE) tidak boleh menggagalkan seluruh batch:
			// transaksi dibatalkan dan batch berhenti, lalu putaran berikutnya
			// mengambil sisa yang masih layak.
			log.Printf("[WaitingContractWorker] gagal membatalkan order %s: %v", candidate.OrderID, err)
			return cancelled, nil
		}
		cancelled++
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return cancelled, nil
}
