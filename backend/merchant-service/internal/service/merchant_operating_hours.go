package service

import (
	"context"
	"errors"
	"strings"
	"tembus/merchant-service/internal/domain"
	"time"

	"github.com/google/uuid"
)

// GetOperatingHours menyediakan konfigurasi jadwal ZIP. Merchant lama yang
// belum pernah menyimpan jadwal per-hari tetap menampilkan konfigurasi nyata
// jam_buka/jam_tutup mereka sebagai fallback, bukan data contoh.
func (s *merchantServiceImpl) GetOperatingHours(ctx context.Context, userID string) (*domain.MerchantOperatingHoursResponse, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	hours, err := s.merchantRepo.GetOperatingHours(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	if len(hours) == 0 {
		hours = defaultOperatingHours(m.JamBuka, m.JamTutup)
	}
	closures, err := s.merchantRepo.ListSpecialClosures(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	return &domain.MerchantOperatingHoursResponse{Hours: hours, Closures: closures}, nil
}

func (s *merchantServiceImpl) ReplaceOperatingHours(ctx context.Context, userID string, hours []domain.MerchantOperatingHour) (*domain.MerchantOperatingHoursResponse, error) {
	m, err := s.requireOwnerMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(hours) != 7 {
		return nil, errors.New("jadwal harus memuat tepat tujuh hari")
	}
	seen := make(map[int]bool, 7)
	var firstOpen *domain.MerchantOperatingHour
	for i := range hours {
		hour := &hours[i]
		if hour.Weekday < 0 || hour.Weekday > 6 || seen[hour.Weekday] {
			return nil, errors.New("weekday jadwal tidak valid atau duplikat")
		}
		seen[hour.Weekday] = true
		hour.MerchantID = m.ID
		if !hour.IsOpen {
			hour.OpensAt, hour.ClosesAt = nil, nil
			hour.LastOrderMinutesBeforeClose = 0
			continue
		}
		if hour.LastOrderMinutesBeforeClose < 0 || hour.LastOrderMinutesBeforeClose > 180 {
			return nil, errors.New("batas last order harus antara 0 dan 180 menit")
		}
		if hour.OpensAt == nil || hour.ClosesAt == nil || !validClock(*hour.OpensAt) || !validClock(*hour.ClosesAt) || *hour.OpensAt == *hour.ClosesAt {
			return nil, errors.New("jam buka dan tutup harus valid serta tidak boleh sama")
		}
		if firstOpen == nil {
			copy := *hour
			firstOpen = &copy
		}
	}
	if err := s.merchantRepo.ReplaceOperatingHours(ctx, m.ID, hours); err != nil {
		return nil, err
	}
	// Kompatibilitas dengan consumer lama dan worker: simpan satu rentang nyata
	// dari hari aktif pertama, sementara worker memakai tabel baru bila tersedia.
	if firstOpen != nil {
		m.JamBuka, m.JamTutup = firstOpen.OpensAt, firstOpen.ClosesAt
		if err := s.merchantRepo.Update(ctx, m); err != nil {
			return nil, err
		}
	}
	return s.GetOperatingHours(ctx, userID)
}

func (s *merchantServiceImpl) CreateSpecialClosure(ctx context.Context, userID string, input domain.CreateMerchantSpecialClosureInput) (*domain.MerchantSpecialClosure, error) {
	m, err := s.requireOwnerMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	label := strings.TrimSpace(input.Label)
	if len(label) == 0 || len(label) > 120 {
		return nil, errors.New("label penutupan harus 1-120 karakter")
	}
	if _, err := time.Parse("2006-01-02", input.ClosureDate); err != nil {
		return nil, errors.New("closure_date harus berformat YYYY-MM-DD")
	}
	return s.merchantRepo.CreateSpecialClosure(ctx, m.ID, input.ClosureDate, label)
}

func (s *merchantServiceImpl) DeleteSpecialClosure(ctx context.Context, userID, closureID string) error {
	m, err := s.requireOwnerMerchant(ctx, userID)
	if err != nil {
		return err
	}
	if _, err := uuid.Parse(closureID); err != nil {
		return errors.New("id penutupan tidak valid")
	}
	return s.merchantRepo.DeleteSpecialClosure(ctx, m.ID, closureID)
}

func defaultOperatingHours(opensAt, closesAt *string) []domain.MerchantOperatingHour {
	hours := make([]domain.MerchantOperatingHour, 7)
	open := opensAt != nil && closesAt != nil && validClock(*opensAt) && validClock(*closesAt) && *opensAt != *closesAt
	for weekday := 0; weekday < 7; weekday++ {
		hours[weekday] = domain.MerchantOperatingHour{Weekday: weekday, IsOpen: open}
		if open {
			hours[weekday].OpensAt = opensAt
			hours[weekday].ClosesAt = closesAt
		}
	}
	return hours
}

func validClock(value string) bool {
	_, err := time.Parse("15:04", value)
	return err == nil
}

// merchantOnboardingActive prefers the canonical lifecycle. The legacy
// verification projection remains only for fixtures and databases that have
// not yet applied the MERCH-2026-001 migration.
func merchantOnboardingActive(m *domain.Merchant) bool {
	if m.OnboardingStatus != "" {
		return m.OnboardingStatus == "ACTIVE"
	}
	return m.VerificationStatus == "approved"
}
