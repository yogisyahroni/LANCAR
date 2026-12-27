package service

import (
	"context"
	"errors"
	"strings"
	"tembus/merchant-service/internal/domain"
	"time"

	"github.com/google/uuid"
)

// ─────────────────────────────────────────────
// Registrasi & Profil
// ─────────────────────────────────────────────

func (s *merchantServiceImpl) Register(ctx context.Context, userID string, req domain.RegisterMerchantRequest) (*domain.Merchant, error) {
	req.NamaToko = strings.TrimSpace(req.NamaToko)
	req.Alamat = strings.TrimSpace(req.Alamat)
	req.MarketCode = strings.ToUpper(strings.TrimSpace(req.MarketCode))
	if req.MarketCode == "" {
		req.MarketCode = "ID-JK"
	}
	if req.NamaToko == "" {
		return nil, errors.New("nama_toko wajib diisi")
	}
	if req.Alamat == "" {
		return nil, errors.New("alamat wajib diisi")
	}
	if len(req.MarketCode) > 32 {
		return nil, errors.New("market_code maksimal 32 karakter")
	}
	if timezone := strings.TrimSpace(req.OperatingTimezone); timezone != "" {
		if _, err := time.LoadLocation(timezone); err != nil {
			return nil, errors.New("operating_timezone tidak valid")
		}
	}
	for _, character := range req.MarketCode {
		if !(character >= 'A' && character <= 'Z') && !(character >= '0' && character <= '9') && character != '-' && character != '_' {
			return nil, errors.New("market_code hanya boleh huruf, angka, tanda hubung, atau underscore")
		}
	}
	if req.KtpPemilikURL == "" || req.FotoTokoURL == "" || req.RekeningURL == "" {
		return nil, errors.New("dokumen wajib: ktp_pemilik_url, foto_tempat_usaha_url, rekening_bank_url")
	}
	// X1: business_type wajib valid kalau dikirim (default 'perorangan').
	bt, err := domain.NormalizeBusinessType(req.BusinessType)
	if err != nil {
		return nil, err
	}
	// FB-094: lokasi toko WAJIB saat daftar (pin di peta di web/Android).
	// Tanpa lokasi: ongkir food salah, "resto terdekat" tidak muncul, approve ditolak admin.
	if req.LokasiLat == nil || req.LokasiLng == nil {
		return nil, errors.New("lokasi toko wajib diisi (lokasi_lat, lokasi_lng) — tandai pin di peta")
	}
	if *req.LokasiLat < -90 || *req.LokasiLat > 90 || *req.LokasiLng < -180 || *req.LokasiLng > 180 {
		return nil, errors.New("lokasi toko tidak valid — periksa kembali pin di peta")
	}
	if *req.LokasiLat == 0 && *req.LokasiLng == 0 {
		return nil, errors.New("lokasi toko tidak valid (0,0) — tandai pin di peta")
	}

	existing, err := s.merchantRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	m := &domain.Merchant{
		ID:                 uuid.New().String(),
		UserID:             userID,
		NamaToko:           req.NamaToko,
		Alamat:             req.Alamat,
		VerificationStatus: "pending", // default — wajib admin approve dulu (FOOD-BIKE-046)
		OnboardingStatus:   "SUBMITTED",
		MarketCode:         req.MarketCode,
		JamBuka:            req.JamBuka,
		JamTutup:           req.JamTutup,
		OperatingTimezone:  strings.TrimSpace(req.OperatingTimezone),
		BusinessType:       bt, // X1: 'perorangan'|'perusahaan'
	}
	if req.LokasiLat != nil {
		m.LokasiLat = req.LokasiLat
	}
	if req.LokasiLng != nil {
		m.LokasiLng = req.LokasiLng
	}

	docs := []domain.MerchantDocument{
		{DocType: "ktp_pemilik", FileURL: req.KtpPemilikURL},
		{DocType: "foto_tempat_usaha", FileURL: req.FotoTokoURL},
		{DocType: "rekening_bank", FileURL: req.RekeningURL},
	}
	if req.NibURL != nil && *req.NibURL != "" {
		docs = append(docs, domain.MerchantDocument{DocType: "nib", FileURL: *req.NibURL})
	}

	// Dokumen pangan opsional saat daftar (FB-092 / ADR 003) — bukan gate.
	foodDocs, err := s.buildFoodDocs(&m, domain.UpdateFoodDocsRequest{
		HalalCertNumber:    req.HalalCertNumber,
		HalalExpiryDate:    req.HalalExpiryDate,
		SertifikatHalalURL: req.SertifikatHalalURL,
		SppIrtNumber:       req.SppIrtNumber,
		SppIrtExpiryDate:   req.SppIrtExpiryDate,
		SppIrtURL:          req.SppIrtURL,
		BpomNumber:         req.BpomNumber,
		BpomExpiryDate:     req.BpomExpiryDate,
		IzinEdarBPOMURL:    req.IzinEdarBPOMURL,
		HalalStatus:        req.HalalStatus,
	})
	if err != nil {
		return nil, err
	}
	docs = append(docs, foodDocs...)

	if existing != nil {
		// Registration requests do not carry the sensitive tax identifier; keep
		// the existing legal-profile value during a rejected-application retry.
		m.NPWP = existing.NPWP
		currentStatus := existing.OnboardingStatus
		if currentStatus == "" && existing.VerificationStatus == "rejected" {
			currentStatus = "REJECTED"
		}
		if currentStatus != "DRAFT" && currentStatus != "REJECTED" {
			return nil, errors.New("merchant sudah terdaftar dan tidak dapat diajukan ulang pada status saat ini")
		}
		m.ID = existing.ID
		if err := s.merchantRepo.Resubmit(ctx, m, docs); err != nil {
			return nil, err
		}
		return s.merchantRepo.GetByID(ctx, m.ID)
	}
	if err := s.merchantRepo.Create(ctx, m, docs); err != nil {
		return nil, err
	}
	return m, nil
}
