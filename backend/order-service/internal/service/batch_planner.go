package service

import (
	"context"
	"log"
	"time"

	"tembus/order-service/internal/domain"
)

// PARITY-2026-003: planner trip courier lintas vertical.
//
// Worker hanya menyuplai kandidat dari database; semua keputusan (kapasitas,
// arah, jarak, SLA, alokasi biaya) diambil domain.TryFormDeliveryBatch supaya
// dapat diuji tanpa I/O. Planner ini tidak mengubah PairFoodBatches: order food
// yang sudah dipairing jalur lama tidak lagi muncul sebagai kandidat karena
// batch_id sudah terisi.

const (
	// defaultDeliveryBatchSLAMinutes dipakai bila sla_configs tidak punya baris
	// untuk model order (mis. tembus_instant). 45 menit adalah SLA leg 1 p2p.
	defaultDeliveryBatchSLAMinutes = 45
	// deliveryBatchCandidateLimit membatasi scan per tick; order lebih tua dari
	// ini sudah melewati SLA dan ditolak planner.
	deliveryBatchCandidateLimit = 200
)

// batchSLAResolver adalah bagian SLARepository yang dibutuhkan planner, supaya
// test cukup mengimplementasikan satu method.
type batchSLAResolver interface {
	GetConfig(ctx context.Context, model string, legNumber int) (*domain.SLAConfig, error)
}

// BatchPlanner membentuk trip generik dari order `searching` dan melepas
// anggota yang order-nya berhenti di tengah jalan.
type BatchPlanner struct {
	repo       domain.DeliveryBatchRepository
	configRepo domain.ConfigRepository
	sla        batchSLAResolver
	now        func() time.Time
}

func NewBatchPlanner(repo domain.DeliveryBatchRepository, configRepo domain.ConfigRepository, sla batchSLAResolver) *BatchPlanner {
	return &BatchPlanner{repo: repo, configRepo: configRepo, sla: sla, now: time.Now}
}

// FormBatches membentuk batch baru. Return jumlah batch yang tersimpan.
func (p *BatchPlanner) FormBatches(ctx context.Context) (int, error) {
	cfg, ok := domain.DefaultDeliveryBatchConfig().Normalize()
	if !ok {
		return 0, nil
	}

	policy := domain.ParseDeliveryBatchPolicy(
		p.configRepo.GetStringConfig(ctx, domain.DeliveryBatchConfigKeyEnabled, "true"),
		p.configRepo.GetStringConfig(ctx, domain.DeliveryBatchConfigKeyDisabledVerticals, ""),
		p.configRepo.GetStringConfig(ctx, domain.DeliveryBatchConfigKeyDisabledMarkets, ""),
	)
	if !policy.Enabled {
		return 0, nil
	}

	snapshots, err := p.repo.ListDeliveryBatchCandidates(ctx, deliveryBatchCandidateLimit)
	if err != nil {
		return 0, err
	}
	if len(snapshots) < 2 {
		return 0, nil
	}

	now := p.now()
	slaMinutes := make(map[string]int, len(snapshots))
	candidates := make([]domain.DeliveryBatchCandidate, 0, len(snapshots))
	for _, s := range snapshots {
		cand, ok := p.toCandidate(ctx, s, slaMinutes)
		if ok {
			candidates = append(candidates, cand)
		}
	}

	claimed := make(map[string]bool, len(candidates))
	formed := 0
	for i := range candidates {
		seed := candidates[i]
		if claimed[seed.OrderID] || !policy.Allows(seed.Vertical, seed.MarketKey) {
			continue
		}
		rest := make([]domain.DeliveryBatchCandidate, 0, len(candidates)-i)
		for j := i + 1; j < len(candidates); j++ {
			cand := candidates[j]
			if claimed[cand.OrderID] || !policy.Allows(cand.Vertical, cand.MarketKey) {
				continue
			}
			rest = append(rest, cand)
		}
		plan, ok := domain.TryFormDeliveryBatch(seed, rest, cfg, now)
		if !ok {
			continue
		}
		if _, err := p.repo.CreateDeliveryBatch(ctx, plan); err != nil {
			log.Printf("[DeliveryBatchPlanner] create batch for %s: %v", seed.OrderID, err)
			continue
		}
		for _, member := range plan.Members {
			claimed[member.OrderID] = true
		}
		formed++
	}
	return formed, nil
}

// ReconcileBatches melepas anggota yang sudah tidak berjalan dan menghitung
// ulang total biaya, sehingga satu order batal tidak menahan anggota lain.
func (p *BatchPlanner) ReconcileBatches(ctx context.Context) (int, error) {
	refs, err := p.repo.ListReleasableDeliveryBatchOrders(ctx)
	if err != nil {
		return 0, err
	}
	released := 0
	for _, ref := range refs {
		if err := p.repo.ReconcileDeliveryBatchOrder(ctx, ref.BatchID, ref.OrderID); err != nil {
			log.Printf("[DeliveryBatchPlanner] release order %s from batch %s: %v", ref.OrderID, ref.BatchID, err)
			continue
		}
		released++
	}
	return released, nil
}

func (p *BatchPlanner) toCandidate(ctx context.Context, s *domain.DeliveryBatchOrderSnapshot, slaMinutes map[string]int) (domain.DeliveryBatchCandidate, bool) {
	vertical := domain.DeliveryBatchVertical(s.Model, s.ServiceSubType)
	minutes, ok := p.slaMinutesFor(ctx, s.Model, slaMinutes)
	if !ok {
		return domain.DeliveryBatchCandidate{}, false
	}
	return domain.DeliveryBatchCandidate{
		OrderID:          s.OrderID,
		Vertical:         vertical,
		MarketKey:        s.MarketKey,
		Currency:         s.Currency,
		PickupLat:        s.PickupLat,
		PickupLng:        s.PickupLng,
		DropoffLat:       s.DropoffLat,
		DropoffLng:       s.DropoffLng,
		WeightKG:         s.WeightKG,
		VolumeM3:         s.VolumeM3,
		SLADeadline:      s.CreatedAt.Add(time.Duration(minutes) * time.Minute),
		CourierCostMinor: s.CourierCostMinor,
	}, true
}

func (p *BatchPlanner) slaMinutesFor(ctx context.Context, model string, cache map[string]int) (int, bool) {
	key := model
	if minutes, ok := cache[key]; ok {
		return minutes, true
	}
	minutes := defaultDeliveryBatchSLAMinutes
	if p.sla != nil {
		if cfg, err := p.sla.GetConfig(ctx, model, 1); err == nil && cfg != nil && cfg.MaxMinutes > 0 {
			minutes = cfg.MaxMinutes
		}
	}
	cache[key] = minutes
	return minutes, true
}
