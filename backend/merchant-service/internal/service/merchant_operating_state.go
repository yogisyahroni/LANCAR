package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"tembus/merchant-service/internal/domain"
	"time"

	"github.com/google/uuid"
)

func (s *merchantServiceImpl) ToggleOpen(ctx context.Context, userID string, isOpen bool) (*domain.Merchant, error) {
	m, err := s.requireOperationalManager(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !merchantOnboardingActive(m) {
		return nil, errors.New("merchant belum disetujui — tidak bisa buka toko")
	}
	// ADR 003: dokumen pangan (halal/SPP-IRT/BPOM) TIDAK lagi jadi gate buka
	// toko — semua status halal boleh buka. Label/filter di sisi customer.
	var stateErr error
	if actorRepo, ok := s.merchantRepo.(domain.MerchantOperatingStateActorRepository); ok {
		stateErr = actorRepo.ToggleOpenAs(ctx, m.ID, userID, isOpen)
	} else {
		stateErr = s.merchantRepo.ToggleOpen(ctx, m.ID, isOpen)
	}
	if stateErr != nil {
		return nil, stateErr
	}
	return s.merchantRepo.GetByID(ctx, m.ID)
}

func (s *merchantServiceImpl) SetAutoAcceptOrders(ctx context.Context, userID string, enabled bool) (*domain.Merchant, error) {
	m, err := s.requireOperationalManager(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !merchantOnboardingActive(m) {
		return nil, errors.New("merchant belum disetujui")
	}
	if enabled {
		provider, ok := s.merchantRepo.(domain.MerchantAutoAcceptReadinessRepository)
		if !ok {
			return nil, errors.New("terima otomatis belum dapat diaktifkan karena kesiapan server belum tersedia")
		}
		readiness, readinessErr := provider.GetAutoAcceptReadiness(ctx, m.ID, userID)
		if readinessErr != nil {
			return nil, fmt.Errorf("gagal memeriksa kesiapan terima otomatis: %w", readinessErr)
		}
		readiness.OutletReady = m.IsOpen && m.OperatingState != domain.OperatingStatePaused && m.OperatingState != domain.OperatingStateTempClosed && m.OperatingState != domain.OperatingStateHoliday && (m.PausedUntil == nil || !m.PausedUntil.After(time.Now().UTC()))
		readiness.Ready = readiness.OutletReady && readiness.MenuReady && readiness.NotificationsReady
		if !readiness.Ready {
			return nil, fmt.Errorf("terima otomatis belum dapat diaktifkan: %s", strings.Join(uniqueDashboardStrings(append(readiness.BlockingReasons, autoAcceptBlockingReasons(*readiness)...)), " "))
		}
	}
	if err := s.merchantRepo.SetAutoAcceptOrders(ctx, m.ID, enabled); err != nil {
		return nil, err
	}
	return s.merchantRepo.GetByID(ctx, m.ID)
}

// Pause (FB-107): pause sementara — merchant tidak terima order baru sampai
// `until`. Auto un-pause oleh order-service (cek paused_until < NOW()).
// Tidak mengubah is_open maupun jam operasional.
func (s *merchantServiceImpl) Pause(ctx context.Context, userID string, until time.Time) (*domain.Merchant, error) {
	m, err := s.requireOperationalManager(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !merchantOnboardingActive(m) {
		return nil, errors.New("merchant belum disetujui")
	}
	if until.Before(time.Now()) {
		return nil, errors.New("waktu pause harus di masa depan")
	}
	if actorRepo, ok := s.merchantRepo.(domain.MerchantOperatingStateActorRepository); ok {
		if err := actorRepo.SetPausedAs(ctx, m.ID, userID, &until); err != nil {
			return nil, err
		}
	} else if err := s.merchantRepo.SetPaused(ctx, m.ID, &until); err != nil {
		return nil, err
	}
	return s.merchantRepo.GetByID(ctx, m.ID)
}

// Resume (FB-107): batalkan pause sementara lebih awal.
func (s *merchantServiceImpl) Resume(ctx context.Context, userID string) (*domain.Merchant, error) {
	m, err := s.requireOperationalManager(ctx, userID)
	if err != nil {
		return nil, err
	}
	if actorRepo, ok := s.merchantRepo.(domain.MerchantOperatingStateActorRepository); ok {
		if err := actorRepo.SetPausedAs(ctx, m.ID, userID, nil); err != nil {
			return nil, err
		}
	} else if err := s.merchantRepo.SetPaused(ctx, m.ID, nil); err != nil {
		return nil, err
	}
	return s.merchantRepo.GetByID(ctx, m.ID)
}

// Busy (FOOD-2026-011): merchant tetap menerima order, tetapi quote Food
// memasukkan tambahan prep yang tersimpan sampai `until`.
func (s *merchantServiceImpl) Busy(ctx context.Context, userID string, until time.Time, extraPrepMinutes int) (*domain.Merchant, error) {
	m, err := s.requireOperationalManager(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !merchantOnboardingActive(m) {
		return nil, errors.New("merchant belum disetujui")
	}
	if until.Before(time.Now()) {
		return nil, errors.New("waktu busy harus di masa depan")
	}
	if extraPrepMinutes < 0 || extraPrepMinutes > 180 {
		return nil, errors.New("extra_prep_minutes harus 0-180")
	}
	actorRepo, actorCapable := s.merchantRepo.(domain.MerchantOperatingStateActorRepository)
	repo, legacyCapable := s.merchantRepo.(interface {
		SetBusy(context.Context, string, *time.Time, int) error
	})
	if !actorCapable && !legacyCapable {
		return nil, errors.New("konfigurasi busy belum tersedia")
	}
	if actorCapable {
		if err := actorRepo.SetBusyAs(ctx, m.ID, userID, &until, extraPrepMinutes); err != nil {
			return nil, err
		}
	} else if err := repo.SetBusy(ctx, m.ID, &until, extraPrepMinutes); err != nil {
		return nil, err
	}
	return s.merchantRepo.GetByID(ctx, m.ID)
}

// OverrideOperatingState applies an audited admin/support state override.
// Merchant self-service pause/busy remain separate so their operational
// semantics cannot be accidentally replaced by an administrative closure.
func (s *merchantServiceImpl) OverrideOperatingState(ctx context.Context, actorID, actorRole, merchantID string, req domain.MerchantOperatingStateOverrideRequest) (*domain.Merchant, error) {
	if _, err := uuid.Parse(actorID); err != nil {
		return nil, errors.New("actor id tidak valid")
	}
	if _, err := uuid.Parse(merchantID); err != nil {
		return nil, errors.New("merchant id tidak valid")
	}
	actorRole = strings.ToLower(strings.TrimSpace(actorRole))
	if !validOperatingStateOverrideRole(actorRole) {
		return nil, errors.New("role tidak berwenang mengubah operating state")
	}
	req.State = strings.ToLower(strings.TrimSpace(req.State))
	req.Reason = strings.TrimSpace(req.Reason)
	if !validOperatingStateOverrideState(req.State) {
		return nil, errors.New("state override tidak valid (open|closed|temp_closed|holiday)")
	}
	if len(req.Reason) < 1 || len(req.Reason) > 500 {
		return nil, errors.New("reason wajib 1-500 karakter")
	}
	if req.State == domain.OperatingStateTempClosed {
		if req.Until == nil || !req.Until.After(time.Now()) {
			return nil, errors.New("until wajib di masa depan untuk temp_closed")
		}
	} else if req.State != domain.OperatingStateHoliday && req.Until != nil {
		return nil, errors.New("until hanya boleh diisi untuk temp_closed atau holiday")
	}
	if req.State == domain.OperatingStateHoliday && req.Until != nil && !req.Until.After(time.Now()) {
		return nil, errors.New("until holiday harus di masa depan")
	}
	repo, ok := s.merchantRepo.(domain.MerchantOperatingStateRepository)
	if !ok {
		return nil, errors.New("konfigurasi operating state belum tersedia")
	}
	if err := repo.SetOperatingStateOverride(ctx, merchantID, actorID, actorRole, req); err != nil {
		return nil, err
	}
	return s.merchantRepo.GetByID(ctx, merchantID)
}

func validOperatingStateOverrideRole(role string) bool {
	switch role {
	case "super_admin", "admin", "ops_admin", "ops_security", "cs_agent", "customer_support", "manager":
		return true
	default:
		return false
	}
}

func validOperatingStateOverrideState(state string) bool {
	switch state {
	case domain.OperatingStateOpen, domain.OperatingStateClosed, domain.OperatingStateTempClosed, domain.OperatingStateHoliday:
		return true
	default:
		return false
	}
}
