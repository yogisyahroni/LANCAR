package worker

import (
	"context"
	"log"
	"time"
)

// PARITY-2026-003: DeliveryBatchWorker menjalankan planner trip generik tiap
// 30 detik. Ia terpisah dari FoodBatchWorker karena batching lintas vertical
// tidak boleh bergantung pada OrderService (dan tidak boleh mengubah
// PairFoodBatches yang sudah berjalan).
type DeliveryBatchPlanner interface {
	FormBatches(ctx context.Context) (int, error)
	ReconcileBatches(ctx context.Context) (int, error)
}

type DeliveryBatchWorker struct {
	planner DeliveryBatchPlanner
	ticker  *time.Ticker
	quit    chan struct{}
}

func NewDeliveryBatchWorker(planner DeliveryBatchPlanner) *DeliveryBatchWorker {
	return &DeliveryBatchWorker{
		planner: planner,
		quit:    make(chan struct{}),
	}
}

func (w *DeliveryBatchWorker) Start() {
	w.ticker = time.NewTicker(30 * time.Second)
	go func() {
		log.Println("DeliveryBatchWorker started")
		for {
			select {
			case <-w.ticker.C:
				w.process()
			case <-w.quit:
				w.ticker.Stop()
				log.Println("DeliveryBatchWorker stopped")
				return
			}
		}
	}()
}

func (w *DeliveryBatchWorker) Stop() {
	close(w.quit)
}

func (w *DeliveryBatchWorker) process() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if released, err := w.planner.ReconcileBatches(ctx); err != nil {
		log.Printf("[DeliveryBatchWorker] Error reconciling delivery batches: %v", err)
	} else if released > 0 {
		log.Printf("[DeliveryBatchWorker] Released %d delivery batch orders", released)
	}

	if formed, err := w.planner.FormBatches(ctx); err != nil {
		log.Printf("[DeliveryBatchWorker] Error forming delivery batches: %v", err)
	} else if formed > 0 {
		log.Printf("[DeliveryBatchWorker] Formed %d delivery batches", formed)
	}
}
