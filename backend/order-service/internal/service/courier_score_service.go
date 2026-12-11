package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"

	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
)

type courierScoreService struct {
	relayRepo domain.CourierPerformanceRepository
}

func NewCourierScoreService(relayRepo domain.CourierPerformanceRepository) domain.CourierScoreService {
	return &courierScoreService{
		relayRepo: relayRepo,
	}
}

// CalculateScore computes the relay score from real performance data in courier_profiles
// and persists the new score and tier to the database.
//
// Score formula (weighted):
//   - On-time delivery rate : 40%
//   - Documentation completion : 30%
//   - Avg partner rating (normalized) : 20%
//   - Complaint absence ratio : 10%
func (s *courierScoreService) CalculateScore(ctx context.Context, courierID uuid.UUID, reason string, orderID *uuid.UUID) error {
	// 1. Fetch actual performance stats from courier_profiles
	stats, err := s.relayRepo.GetCourierPerformanceStats(ctx, courierID)
	if err != nil {
		return fmt.Errorf("failed to fetch courier performance stats for %s: %w", courierID, err)
	}

	// 2. Derive normalised ratios (guard against division by zero for new couriers)
	ontimePct := 1.0
	if stats.TotalDeliveries > 0 {
		ontimePct = float64(stats.OntimeDeliveries) / float64(stats.TotalDeliveries)
	}

	docsComplete := stats.DocsCompletePct / 100.0

	partnerRatingsAvg := stats.AvgPartnerRating / 5.0 // normalise 1-5 → 0-1

	// complaint_ratio_pct is already 0-100; invert so 0% complaints = 1.0 score
	complaintRatioInv := 1.0 - (stats.ComplaintRatioPct / 100.0)
	if complaintRatioInv < 0 {
		complaintRatioInv = 0
	}

	// 3. Weighted calculation → result in 1.0–5.0 range
	newScore := (ontimePct * 0.40 * 5.0) +
		(docsComplete * 0.30 * 5.0) +
		(partnerRatingsAvg * 0.20 * 5.0) +
		(complaintRatioInv * 0.10 * 5.0)

	// Clamp and round to 2 decimal places
	if newScore > 5.0 {
		newScore = 5.0
	}
	if newScore < 1.0 {
		newScore = 1.0
	}
	newScore = math.Round(newScore*100) / 100

	currentScore := stats.CourierScore
	currentTier := stats.Tier

	// 4. No-op if score hasn't changed
	if currentScore == newScore {
		return nil
	}

	// 5. Determine new tier and whether it changed
	newTier, tierChanged := s.CheckTierPromotion(ctx, courierID, newScore)
	// Override: if tier hasn't changed, keep existing tier
	if !tierChanged {
		newTier = currentTier
	}

	var tierBefore, tierAfter *string
	if tierChanged {
		tierBefore = &currentTier
		tierAfter = &newTier
	}

	// 6. Persist score history for audit trail
	history := &domain.CourierScoreHistory{
		CourierID:    courierID,
		ScoreBefore:  currentScore,
		ScoreAfter:   newScore,
		ChangeReason: reason,
		OrderID:      orderID,
		TierBefore:   tierBefore,
		TierAfter:    tierAfter,
	}

	if err := s.relayRepo.RecordScoreHistory(ctx, history); err != nil {
		return fmt.Errorf("failed to record relay score history: %w", err)
	}

	// 7. Persist new score and tier to courier_profiles
	if err := s.relayRepo.UpdateCourierScore(ctx, courierID, newScore, newTier); err != nil {
		return fmt.Errorf("failed to update courier relay score: %w", err)
	}

	// 8. Emit business rules for critical thresholds
	// Score < 3.5: flag for retraining
	// Score < 3.0: flag for auto-suspension
	// Threshold events di-log sebagai audit trail dan akan di-consume oleh
	// admin dashboard via log aggregation (Loki). Event Redis Pub/Sub akan
	// ditambahkan saat Redis-based notifikasi admin sudah diimplementasikan.
	if newScore < 3.0 {
		slog.WarnContext(ctx, "[courier_score] kurir mendekati batas suspend otomatis",
			"courier_id", courierID,
			"new_score", newScore,
			"threshold", 3.0,
			"action_required", "courier:suspend_flag",
		)
	} else if newScore < 3.5 {
		slog.WarnContext(ctx, "[courier_score] kurir disarankan untuk pelatihan ulang",
			"courier_id", courierID,
			"new_score", newScore,
			"threshold", 3.5,
			"action_required", "courier:retrain_flag",
		)
	}

	return nil
}

// AdminOverrideScore allows a super_admin to manually set a courier's relay score with an audit note.
func (s *courierScoreService) AdminOverrideScore(ctx context.Context, courierID uuid.UUID, newScore float64, adminID uuid.UUID, note string) error {
	// 1. Fetch current score and tier from DB (not hardcoded)
	stats, err := s.relayRepo.GetCourierPerformanceStats(ctx, courierID)
	if err != nil {
		return fmt.Errorf("failed to fetch current courier stats for override: %w", err)
	}

	currentScore := stats.CourierScore
	currentTier := stats.Tier

	newTier, tierChanged := s.CheckTierPromotion(ctx, courierID, newScore)
	if !tierChanged {
		newTier = currentTier
	}

	var tierBefore, tierAfter *string
	if tierChanged {
		tierBefore = &currentTier
		tierAfter = &newTier
	}

	history := &domain.CourierScoreHistory{
		CourierID:    courierID,
		ScoreBefore:  currentScore,
		ScoreAfter:   newScore,
		ChangeReason: "admin_override",
		AdminID:      &adminID,
		AdminNote:    &note,
		TierBefore:   tierBefore,
		TierAfter:    tierAfter,
	}

	if err := s.relayRepo.RecordScoreHistory(ctx, history); err != nil {
		return fmt.Errorf("failed to record admin override history: %w", err)
	}

	if err := s.relayRepo.UpdateCourierScore(ctx, courierID, newScore, newTier); err != nil {
		return fmt.Errorf("failed to persist admin override score: %w", err)
	}

	return nil
}

func (s *courierScoreService) AdminOverrideTier(ctx context.Context, courierID uuid.UUID, newTier string, adminID uuid.UUID, note string) error {
	err := s.relayRepo.UpdateCourierTier(ctx, courierID, newTier)
	if err != nil {
		return err
	}
	return nil
}

func (s *courierScoreService) ListCourierPerformanceStats(ctx context.Context, limit, offset int, search string) ([]*domain.CourierPerformanceStats, error) {
	return s.relayRepo.ListCourierPerformanceStats(ctx, limit, offset, search)
}

// CheckTierPromotion determines the new tier based on score thresholds and compares it
// with the courier's current tier from the database.
func (s *courierScoreService) CheckTierPromotion(ctx context.Context, courierID uuid.UUID, newScore float64) (string, bool) {
	// Determine new tier from score thresholds
	newTier := "standart"
	if newScore >= 4.8 {
		newTier = "god_mode"
	} else if newScore >= 4.5 {
		newTier = "gold"
	} else if newScore >= 4.0 {
		newTier = "silver"
	}

	// Fetch current tier from DB to detect change
	stats, err := s.relayRepo.GetCourierPerformanceStats(ctx, courierID)
	if err != nil {
		// If we can't fetch the current tier, assume no change to be safe
		return newTier, false
	}

	currentTier := stats.Tier

	if currentTier != newTier {
		return newTier, true
	}

	return newTier, false
}
