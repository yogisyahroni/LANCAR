package service

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"log"
	"tembus/order-service/internal/domain"
	"time"
)

func (f *foodOrderService) ProcessFoodPrepTransitions(ctx context.Context) error {
	s := f.core

	if s.foodRepo == nil {
		return nil // food belum di-wire — skip aman
	}

	// 1) preparing → searching
	prepping, err := s.foodRepo.GetPreparingFoodOrders(ctx)
	if err != nil {
		return fmt.Errorf("get preparing food orders: %w", err)
	}
	for _, o := range prepping {
		if err := s.orderRepo.UpdateStatus(ctx, o.ID, domain.StatusSearching); err != nil {
			log.Printf("[FoodPrepWorker] gagal transisi %s → searching: %v", o.ID, err)
			continue
		}
		s.publishOrderEvent(ctx, o.ID, domain.StatusSearching, "Makanan hampir siap — mencari driver terdekat")
	}

	// 2) pending_merchant timeout → auto-cancel
	timeouts, err := s.foodRepo.GetPendingMerchantFoodOrders(ctx, 3*time.Minute)
	if err != nil {
		return fmt.Errorf("get pending merchant timeouts: %w", err)
	}
	for _, o := range timeouts {
		if err := s.foodRepo.RejectFoodOrder(ctx, o.ID, "merchant_timeout_3m"); err != nil {
			log.Printf("[FoodPrepWorker] gagal auto-cancel %s: %v", o.ID, err)
			continue
		}
		s.publishOrderEvent(ctx, o.ID, domain.StatusCancelled, "Merchant tidak merespon dalam 3 menit — order dibatalkan otomatis")
		// FB-081: auto-cancel karena merchant tidak merespon → refund 100%
		// (status asal pending_merchant = free window).
		// FB-082: fee di-charge ke merchant (piutang).
		s.triggerRefundOnCancel(ctx, o.ID, "Merchant tidak merespon dalam 3 menit", domain.StatusPendingMerchant, "merchant")
	}

	return nil
}

func (f *foodOrderService) ProcessScheduledOrderActivation(ctx context.Context) error {
	s := f.core

	if s.foodRepo == nil {
		return nil // food belum di-wire — skip aman
	}

	due, err := s.foodRepo.GetScheduledFoodOrdersDue(ctx)
	if err != nil {
		return fmt.Errorf("get scheduled food orders due: %w", err)
	}
	if len(due) == 0 {
		return nil
	}

	now := time.Now()
	for _, so := range due {
		// Re-validasi merchant (bisa berubah sejak order dibuat).
		merchant, errM := s.foodRepo.GetFoodMerchant(ctx, so.MerchantID)
		if errM != nil {
			log.Printf("[ScheduledOrderWorker] gagal load merchant %s untuk order %s: %v", so.MerchantID, so.OrderID, errM)
			// Jangan cancel karena error teknis — biarkan di run berikutnya.
			continue
		}
		valid := merchant != nil &&
			merchant.VerificationStatus == "approved" &&
			validateFoodMerchantOperatingState(merchant) == nil
		// Jam operasional saat aktivasi (timezone merchant).
		// M2: kalau belum jam buka → JANGAN cancel, tunggu tick berikutnya
		// (merchant baru is_open pagi hari; auto-cancel prematur merugikan).
		// M3: dukung rentang lintas tengah malam.
		// m3: aktivasi tepat jam tutup (nowMin == closeMin) dianggap TUTUP.
		activationLocation := platformDefaultLocation()
		if merchant != nil {
			activationLocation = foodMerchantTimezone(merchant.OperatingTimezone)
		}
		nowJkt := now.In(activationLocation)
		nowMin := nowJkt.Hour()*60 + nowJkt.Minute()
		if valid && merchant.JamBuka != nil && merchant.JamTutup != nil {
			openH, openM, errO := parseHHMM(*merchant.JamBuka)
			closeH, closeM, errC := parseHHMM(*merchant.JamTutup)
			if errO == nil && errC == nil {
				openMin := openH*60 + openM
				closeMin := closeH*60 + closeM
				if closeMin < openMin {
					// Lintas tengah malam: tutup kalau di luar [buka..24:00] ∪ [00:00..tutup]
					if nowMin < openMin && nowMin > closeMin {
						log.Printf("[ScheduledOrderWorker] %s: di luar jam operasional %s–%s (lintas tengah malam) — skip, coba tick berikutnya", so.OrderID, *merchant.JamBuka, *merchant.JamTutup)
						continue
					}
				} else if nowMin < openMin {
					// M2: BELUM jam buka → skip (jangan cancel), tunggu tick berikutnya.
					log.Printf("[ScheduledOrderWorker] %s: belum jam buka (%s) — skip, coba tick berikutnya", so.OrderID, *merchant.JamBuka)
					continue
				} else if nowMin >= closeMin {
					// m3: sudah lewat/tepat jam tutup → cancel.
					valid = false
				}
			}
		}

		if !valid {
			reason := "merchant_tidak_tersedia_saat_aktivasi"
			if errC := s.foodRepo.CancelScheduledFoodOrder(ctx, so.OrderID, reason); errC != nil {
				log.Printf("[ScheduledOrderWorker] gagal auto-cancel scheduled %s: %v", so.OrderID, errC)
				continue
			}
			s.publishOrderEvent(ctx, so.OrderID, domain.StatusCancelled,
				"Maaf, merchant tidak bisa menerima pesanan terjadwal kamu saat ini — dana dikembalikan penuh")
			s.triggerRefundOnCancel(ctx, so.OrderID,
				"Merchant tidak bisa menerima pesanan terjadwal saat aktivasi", domain.StatusScheduled, "platform")
			// m2-AUDIT-FIX: triggerRefundOnCancel sudah mengirim
			// NotifyCustomerOrderCancelled — tidak perlu push kedua (duplikat).
			log.Printf("[ScheduledOrderWorker] auto-cancel scheduled %s (merchant tidak valid)", so.OrderID)
			continue
		}

		// Valid → aktivasi.
		if errA := s.foodRepo.ActivateScheduledFoodOrder(ctx, so.OrderID); errA != nil {
			log.Printf("[ScheduledOrderWorker] gagal aktivasi scheduled %s: %v", so.OrderID, errA)
			continue
		}
		if merchant.AutoAcceptOrders {
			prep := so.PrepTimeMinutes
			if prep <= 0 {
				prep = 15
			}
			if merchant.BusyUntil != nil && merchant.BusyUntil.After(now) {
				prep += merchant.BusyExtraPrepMinutes
			}
			if errAA := s.foodRepo.AcceptFoodOrder(ctx, so.OrderID, prep); errAA != nil {
				log.Printf("[ScheduledOrderWorker] auto-accept gagal %s: %v", so.OrderID, errAA)
			} else {
				s.publishOrderEvent(ctx, so.OrderID, domain.StatusPreparing,
					"Pesanan terjadwal diterima otomatis — makanan sedang disiapkan")
				if s.pushSvc != nil {
					_ = s.pushSvc.NotifyCustomerMerchantAccepted(ctx, so.OrderID,
						"Pesanan terjadwal diterima otomatis — makanan sedang disiapkan")
				}
				if s.notificationSvc != nil {
					_ = s.notificationSvc.Send(ctx, domain.NotificationRequest{
						UserID:  so.CustomerID,
						Title:   "Pesanan diterima otomatis",
						Message: "Pesanan terjadwal diterima otomatis — makanan sedang disiapkan",
						Channel: domain.ChannelPush,
						Data:    map[string]string{"type": "merchant_accepted", "order_id": so.OrderID, "order_no": so.OrderNumber},
					})
				}
				continue
			}
		}
		s.publishOrderEvent(ctx, so.OrderID, domain.StatusPendingMerchant,
			"Pesanan terjadwal kamu mulai diproses merchant")
		if s.pushSvc != nil {
			if errN := s.pushSvc.NotifyMerchantNewOrder(ctx, so.OrderID); errN != nil {
				log.Printf("[ScheduledOrderWorker] gagal notify merchant order %s: %v", so.OrderID, errN)
			}
		}
		log.Printf("[ScheduledOrderWorker] aktivasi scheduled %s → pending_merchant", so.OrderID)
	}

	return nil
}

func (f *foodOrderService) PairFoodBatches(ctx context.Context) error {
	s := f.core

	if s.foodRepo == nil {
		return nil // food belum di-wire — skip aman
	}

	const (
		maxRadiusKM = 1.5
		maxETAMin   = 30
	)

	candidates, err := s.foodRepo.GetSearchingFoodOrdersForBatch(ctx)
	if err != nil {
		return fmt.Errorf("get searching food orders for batch: %w", err)
	}

	paired := make(map[string]bool, len(candidates))
	for _, o := range candidates {
		if paired[o.ID] {
			continue
		}
		// Cari pasangan yang juga masih searching & tanpa batch
		cand, distM, err := s.foodRepo.FindBatchCandidate(ctx, o.ID, maxRadiusKM)
		if err != nil {
			log.Printf("[FoodBatchWorker] FindBatchCandidate %s: %v", o.ID, err)
			continue
		}
		if cand == nil {
			continue // tidak ada pasangan — order jalan solo (GATE)
		}

		// Ambil merchant_id order A (pasangan pasti merchant sama — query menjamin)
		orderA, err := s.orderRepo.GetByID(ctx, o.ID)
		if err != nil {
			continue
		}
		batch := &domain.FoodBatch{
			ID:               uuid.New().String(),
			MerchantID:       *orderA.MerchantID,
			DropoffDistanceM: int(distM),
			MaxETAMinutes:    maxETAMin,
		}
		if err := s.foodRepo.CreateFoodBatch(ctx, batch, o.ID, cand.ID); err != nil {
			log.Printf("[FoodBatchWorker] CreateFoodBatch %s+%s: %v", o.ID, cand.ID, err)
			continue
		}

		paired[o.ID] = true
		paired[cand.ID] = true
		log.Printf("[FoodBatchWorker] batch %s terbentuk: %s + %s (jarak dropoff %dm)", batch.ID, o.ID, cand.ID, int(distM))

		// Notify kedua customer — pesanan digabung 1 trip, ETA tetap aman
		for _, oid := range []string{o.ID, cand.ID} {
			s.publishOrderEvent(ctx, oid, domain.StatusSearching,
				"Pesanan digabung dengan pesanan lain di sekitar — driver akan antar keduanya dalam satu perjalanan")
		}
	}

	return nil
}
