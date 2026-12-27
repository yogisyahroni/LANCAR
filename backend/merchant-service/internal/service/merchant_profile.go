package service

import (
	"context"
	"errors"
	"strings"
	"tembus/merchant-service/internal/domain"
	"time"
)

func (s *merchantServiceImpl) GetProfile(ctx context.Context, userID string) (*domain.Merchant, error) {
	return s.merchantRepo.GetByUserID(ctx, userID)
}

func (s *merchantServiceImpl) UpdateProfile(ctx context.Context, userID string, req domain.UpdateMerchantRequest) (*domain.Merchant, error) {
	m, err := s.requireOwnerMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	if req.PayoutSchedule != nil || req.NPWP != nil {
		if len(strings.TrimSpace(req.IdempotencyKey)) < 12 {
			return nil, errors.New("idempotency_key minimal 12 karakter untuk konfigurasi payout")
		}
		if err := s.requireApprovedHighRisk(ctx, userID, m.ID, req.ApprovalID, "merchant_config"); err != nil {
			return nil, err
		}
	}
	if req.NamaToko != nil {
		value := strings.TrimSpace(*req.NamaToko)
		if value == "" {
			return nil, errors.New("nama toko wajib diisi")
		}
		if len([]rune(value)) > 150 {
			return nil, errors.New("nama toko maksimal 150 karakter")
		}
		m.NamaToko = value
	}
	if req.Alamat != nil {
		value := strings.TrimSpace(*req.Alamat)
		if value == "" {
			return nil, errors.New("alamat wajib diisi")
		}
		if len([]rune(value)) > 500 {
			return nil, errors.New("alamat maksimal 500 karakter")
		}
		m.Alamat = value
	}
	if req.OutletName != nil {
		value := strings.TrimSpace(*req.OutletName)
		if value == "" {
			return nil, errors.New("nama cabang wajib diisi")
		}
		if len([]rune(value)) > 120 {
			return nil, errors.New("nama cabang maksimal 120 karakter")
		}
		m.OutletName = value
	}
	if req.ShortDescription != nil {
		value := strings.TrimSpace(*req.ShortDescription)
		if len([]rune(value)) > 200 {
			return nil, errors.New("deskripsi restoran maksimal 200 karakter")
		}
		m.ShortDescription = value
	}
	if req.PrimaryCategories != nil {
		if len(req.PrimaryCategories) > 5 {
			return nil, errors.New("kategori utama maksimal 5 pilihan")
		}
		categories := make([]string, 0, len(req.PrimaryCategories))
		seen := make(map[string]struct{}, len(req.PrimaryCategories))
		for _, category := range req.PrimaryCategories {
			value := strings.TrimSpace(category)
			if value == "" || len([]rune(value)) > 60 {
				return nil, errors.New("nama kategori wajib diisi dan maksimal 60 karakter")
			}
			key := strings.ToLower(value)
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			categories = append(categories, value)
		}
		m.PrimaryCategories = categories
	}
	if req.BannerURL != nil {
		value := strings.TrimSpace(*req.BannerURL)
		if value != "" && !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") {
			return nil, errors.New("alamat banner tidak valid")
		}
		if len(value) > 2048 {
			return nil, errors.New("alamat banner terlalu panjang")
		}
		m.BannerURL = value
	}
	if req.LogoURL != nil {
		value := strings.TrimSpace(*req.LogoURL)
		if value != "" && !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") {
			return nil, errors.New("alamat logo tidak valid")
		}
		if len(value) > 2048 {
			return nil, errors.New("alamat logo terlalu panjang")
		}
		m.LogoURL = value
	}
	if req.LokasiLat != nil {
		m.LokasiLat = req.LokasiLat
	}
	if req.LokasiLng != nil {
		m.LokasiLng = req.LokasiLng
	}
	if req.JamBuka != nil {
		m.JamBuka = req.JamBuka
	}
	if req.JamTutup != nil {
		m.JamTutup = req.JamTutup
	}
	if req.OperatingTimezone != nil {
		tz := strings.TrimSpace(*req.OperatingTimezone)
		if tz == "" {
			return nil, errors.New("operating_timezone tidak boleh kosong")
		}
		if _, err := time.LoadLocation(tz); err != nil {
			return nil, errors.New("operating_timezone tidak valid")
		}
		m.OperatingTimezone = tz
	}
	// FB-109: minimum subtotal order — 0 = tanpa batas minimum.
	if req.MinOrderIDR != nil {
		if *req.MinOrderIDR < 0 {
			return nil, errors.New("min_order_idr tidak boleh negatif")
		}
		m.MinOrderIDR = *req.MinOrderIDR
	}
	if req.PayoutSchedule != nil {
		if *req.PayoutSchedule != "daily" && *req.PayoutSchedule != "weekly" && *req.PayoutSchedule != "monthly" {
			return nil, errors.New("payout_schedule harus daily, weekly, atau monthly")
		}
		m.PayoutSchedule = *req.PayoutSchedule
	}
	if req.NPWP != nil {
		value := strings.TrimSpace(*req.NPWP)
		if len(value) > 32 {
			return nil, errors.New("npwp maksimal 32 karakter")
		}
		if value == "" {
			m.NPWP = nil
		} else {
			m.NPWP = &value
		}
	}
	if err := s.merchantRepo.Update(ctx, m); err != nil {
		return nil, err
	}
	return s.merchantRepo.GetByID(ctx, m.ID)
}
