package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/pkg/resilience"

	"github.com/google/uuid"
)

// ============================================================
// FOOD-BIKE-025 — Driver Penalty Service (Anti-Ghosting)
// Kategorisasi ghosting (silent/soft/coerced) + potongan bertingkat.
// Potongan di-freeze dari saldo driver via payment-service hold-deduct.
// ============================================================

// Deduction tiers (IDR) — self-funding: potongan masuk ke hold reserve,
// bukan "bakar modal". Nilai bisa dikonfigurasi via system_configs.
const (
	defaultSilentCancelDeduction  = 50000 // accept lalu batal diam-diam
	defaultSoftGhostingDeduction  = 30000 // accept tapi tidak bergerak
	defaultCoercedCancelDeduction = 0     // bukan salah driver — tidak dipotong
	defaultNoShowPickupDeduction  = 25000
)

type driverPenaltyService struct {
	repo       domain.DriverIncentiveRepository
	configRepo domain.ConfigRepository
}

func NewDriverPenaltyService(repo domain.DriverIncentiveRepository, configRepo domain.ConfigRepository) domain.DriverPenaltyService {
	return &driverPenaltyService{repo: repo, configRepo: configRepo}
}

func (s *driverPenaltyService) CalculateDeduction(ctx context.Context, violation domain.ViolationType) int64 {
	switch violation {
	case domain.ViolationSilentCancel:
		return int64(s.configRepo.GetIntConfig(ctx, "penalty_silent_cancel_idr", defaultSilentCancelDeduction))
	case domain.ViolationSoftGhosting:
		return int64(s.configRepo.GetIntConfig(ctx, "penalty_soft_ghosting_idr", defaultSoftGhostingDeduction))
	case domain.ViolationCoercedCancel:
		return int64(s.configRepo.GetIntConfig(ctx, "penalty_coerced_cancel_idr", defaultCoercedCancelDeduction))
	case domain.ViolationNoShowPickup:
		return int64(s.configRepo.GetIntConfig(ctx, "penalty_no_show_pickup_idr", defaultNoShowPickupDeduction))
	default:
		return 0
	}
}

func (s *driverPenaltyService) RecordGhosting(ctx context.Context, driverUserID uuid.UUID, orderID uuid.UUID, violation domain.ViolationType, evidenceRef string) (*domain.DriverPenaltyLog, error) {
	if violation == domain.ViolationNone {
		return nil, fmt.Errorf("violation type required")
	}

	// users.id → courier_profiles.id (FK tabel penalty). Kini identitas kurir
	// hidup di order_legs.courier_id (LEG-2026-001), bukan kolom orders.
	driverProfileID, err := s.repo.ResolveCourierProfileID(ctx, driverUserID)
	if err != nil {
		return nil, fmt.Errorf("resolve courier profile: %w", err)
	}

	deduction := s.CalculateDeduction(ctx, violation)

	logEntry := &domain.DriverPenaltyLog{
		DriverID:       driverProfileID,
		OrderID:        orderID,
		ViolationType:  violation,
		AmountDeducted: deduction,
		EvidenceRef:    evidenceRef,
		AppealStatus:   domain.AppealNone,
	}
	if err := s.repo.InsertPenaltyLog(ctx, logEntry); err != nil {
		return nil, fmt.Errorf("insert penalty log: %w", err)
	}

	// Penalty > 0 → freeze saldo via payment-service (hold). Idempotent per order.
	if deduction > 0 {
		referenceID := fmt.Sprintf("PENALTY-%s", orderID.String())
		callHoldDeduct(driverUserID, deduction, referenceID)
		// Update daily points: ghost_penalties bertambah, poin tidak (penalti).
		//
		// Denda hold SUDAH dipotong, jadi kegagalan ini tidak boleh membatalkannya.
		// Tetapi tanpa catatan poin, penghitungan ghosting berikutnya (yang dipakai
		// untuk menaikkan denda) akan memakai angka lama — denda tetap dipotong
		// sementara riwayatnya tidak mencerminkan pelanggaran.
		if err := s.repo.UpsertDailyPoints(ctx, driverProfileID, time.Now(), 0, 0, 1); err != nil {
			slog.ErrorContext(ctx, "ghost penalty points NOT recorded — hold was deducted but history does not show it",
				"driver_profile_id", driverProfileID, "reference_id", referenceID, "error", err)
		}
	}

	slog.Info("ghosting_recorded",
		"driver_user_id", driverUserID, "order_id", orderID,
		"violation", violation, "deduction_idr", deduction)

	return logEntry, nil
}

func (s *driverPenaltyService) Appeal(ctx context.Context, penaltyID uuid.UUID, status domain.AppealStatus) error {
	if status != domain.AppealSubmitted && status != domain.AppealApproved && status != domain.AppealRejected {
		return fmt.Errorf("invalid appeal status %q", status)
	}
	return s.repo.UpdateAppealStatus(ctx, penaltyID, status)
}

func (s *driverPenaltyService) ListByDriver(ctx context.Context, driverID uuid.UUID, limit, offset int) ([]*domain.DriverPenaltyLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.ListPenaltiesByDriver(ctx, driverID, limit, offset)
}

// callHoldDeduct memanggil payment-service /api/internal/wallet/hold-deduct
// (FOOD-BIKE-024). Non-blocking: kegagalan dicatat, tidak menggagalkan transaksi.
func callHoldDeduct(driverUserID uuid.UUID, amount int64, referenceID string) {
	paymentServiceURL := os.Getenv("PAYMENT_SERVICE_URL")
	if paymentServiceURL == "" {
		paymentServiceURL = "http://payment-service:8084"
	}

	payload := map[string]interface{}{
		"driver_id":    driverUserID,
		"amount":       amount,
		"reference_id": referenceID,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		slog.Error("hold_deduct_marshal_failed", "error", err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Percobaan ulang aman karena penerimanya idempoten: DeductFromHold di
	// payment-service memanggil GetTransactionByReferenceID lebih dulu dan
	// berhenti bila reference ini sudah pernah diproses
	// (wallet_service.go, hold_deduct_idempotent_skip). Tanpa jaminan itu,
	// mengulang pemotongan hold bisa menahan saldo driver dua kali.
	//
	// Request dibangun ulang tiap percobaan karena body adalah io.Reader sekali
	// pakai. 5xx dan kegagalan transport diulang; 4xx tidak, karena permintaan
	// yang sama akan ditolak dengan cara yang sama.
	var (
		lastErr  error
		lastResp *http.Response
	)
	retryErr := resilience.WithRetry(ctx, resilience.DefaultRetryConfig(), func() (bool, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, paymentServiceURL+"/api/internal/wallet/hold-deduct", bytes.NewReader(body))
		if err != nil {
			lastErr = err
			return false, lastErr
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-API-Key", os.Getenv("INTERNAL_API_KEY"))

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			lastErr = err
			return true, lastErr
		}
		if resp.StatusCode >= 500 {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("hold_deduct status %d", resp.StatusCode)
			return true, lastErr
		}
		lastErr = nil
		lastResp = resp
		return false, nil
	})
	if retryErr != nil {
		slog.Error("hold_deduct_call_failed", "error", lastErr, "reference_id", referenceID)
		return
	}
	defer lastResp.Body.Close()

	if lastResp.StatusCode >= 300 {
		slog.Warn("hold_deduct_rejected", "status", lastResp.StatusCode, "reference_id", referenceID)
		return
	}
	slog.Info("hold_deduct_completed", "reference_id", referenceID, "amount", amount)
}
