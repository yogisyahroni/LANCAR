package main

import (
	"log"
	"os"

	"context"
	notificationinfra "tembus/order-service/internal/infrastructure/notification"
	"tembus/order-service/internal/repository"
	"tembus/order-service/internal/service"
	"tembus/order-service/internal/worker"
	"time"

	"tembus/pkg/logger"

	_ "github.com/lib/pq"
	_ "tembus/order-service/internal/handler/docs"
)

// phaseWorkers mirrors the matching span of the original straight-line main.
func (a *app) phaseWorkers() {
	// Background Workers
	a.surgeWorker = worker.NewSurgeWorker(a.rdb, worker.NewPostgresSurgeDataStore(a.readDB), a.configRepo)
	go a.surgeWorker.Start(context.Background())

	a.monitorWorker = worker.NewOrderMonitorWorker(a.pgRepo, a.orderSvc, 15*time.Minute)
	go a.monitorWorker.Start(context.Background())

	a.paymentLinkWorker = worker.NewPaymentLinkWorker(a.paymentLinkSvc)
	go a.paymentLinkWorker.Start(context.Background())

	a.tierWorker = worker.NewTierEvaluatorWorker(a.db)
	go a.tierWorker.Start(context.Background())

	// Start rating reminder worker: runs every 15 mins, max 4 reminders, interval 12 hours
	a.ratingReminderWorker = worker.NewRatingReminderWorker(a.pgRepo, a.notificationSvc, 15*time.Minute, 4, 12)
	go a.ratingReminderWorker.Start(context.Background())

	a.slaWorker = worker.NewSLAWorker(a.slaSvc)
	a.slaWorker.Start()
	// F5: sapuan kontrak tunggu. Dijalankan setelah SLA karena keduanya membaca
	// order yang sama; sapuan ini hanya menyentuh order yang kontraknya sudah
	// lewat, dan setiap batch memakai transaksi sendiri agar satu order bermasalah
	// tidak menahan yang lain.
	a.waitingContractWorker = worker.NewWaitingContractWorker(a.db, a.ridePricingRepo)
	// Sapuan menulis refund 'pending' saat membatalkan; tanpa pemroses ini baris
	// itu tidak pernah diproses dan uang penumpang tidak kembali.
	a.waitingContractWorker.SetRefundProcessor(a.refundSvc)
	a.waitingContractWorker.Start()
	a.foodPrepWorker = worker.NewFoodPrepWorker(a.orderSvc) // FOOD-BIKE-022
	a.foodPrepWorker.Start()
	a.foodBatchWorker = worker.NewFoodBatchWorker(a.orderSvc) // FB-088
	a.foodBatchWorker.Start()
	// PARITY-2026-003: batching generik lintas vertical, terpisah dari food.
	a.deliveryBatchWorker = worker.NewDeliveryBatchWorker(
		service.NewBatchPlanner(a.pgRepo, a.configRepo, a.slaRepo),
	)
	a.deliveryBatchWorker.Start()
	a.scheduledOrderWorker = worker.NewScheduledOrderWorker(a.orderSvc) // FB-123
	a.scheduledOrderWorker.Start()
	a.ghostDetectWorker = worker.NewGhostDetectionWorker(a.pgRepo, a.penaltySvc) // FOOD-BIKE-066
	go a.ghostDetectWorker.Start(context.Background())

	// LEG-2026-001 decision 4.2: nightly sweep for rows the lifecycle
	// triggers cannot see (orders without legs, active-work legs without a
	// courier, leg/order status drift). Read-only against the replica.
	legReconSvc := service.NewLegReconciliationService(
		repository.NewLegReconciliationRepo(a.readDB),
		a.notificationSvc,
		os.Getenv("LEG_RECONCILIATION_ALERT_USER_ID"),
	)
	legReconWorker := worker.NewLegReconciliationWorker(legReconSvc)
	legReconWorker.Start()

	// LAUNCH-6: Data retention cleanup worker
	worker.StartCleanupWorker(a.db)

	// F8: safety recording retention. Deadlines are stored per recording, so the
	// sweep only needs the repository; it deletes audio whose window has passed
	// and that no incident points at.
	worker.StartRideAudioPurgeWorker(a.pgRepo)

	if a.tq != nil {
		taskWorker := worker.NewTaskWorker(a.tq, a.pgRepo, a.notificationSvc, a.notifRepo, a.insuranceSvc, a.courierScoreSvc, a.analyticsSvc)
		// 💬 Chat service untuk auto-message sistem (mis. "Kurir sudah tiba")
		taskWorker.SetChatService(a.chatSvc)
		taskWorker.SetNotificationDeliveryProvider(notificationinfra.NewHTTPDeliveryProvider(a.notifRepo))
		go func() {
			if err := taskWorker.Start(context.Background()); err != nil {
				log.Printf("Failed to start task worker: %v", err)
			}
		}()
	}

	// Merchant Escrow Settlement Worker (runs every 5 minutes)
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
			if err := a.merchantSettlementSvc.ProcessPendingSettlements(ctx); err != nil {
				logger.Error("Merchant settlement cron failed", "error", err)
			}
			cancel()
		}
	}()

}
