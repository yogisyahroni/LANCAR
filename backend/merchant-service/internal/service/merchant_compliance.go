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

// GetEnforcementStatus exposes the policy overlay to the merchant owner. The
// action itself remains database-authoritative; the app cannot clear or
// reinterpret a suspension locally.
func (s *merchantServiceImpl) GetEnforcementStatus(ctx context.Context, userID string) (*domain.MerchantEnforcementStatus, error) {
	merchant, err := s.requireOwnerMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	if s.enforcementRepo == nil {
		return nil, errors.New("konfigurasi merchant enforcement belum tersedia")
	}
	if err := s.enforcementRepo.Refresh(ctx); err != nil {
		return nil, err
	}
	return s.enforcementRepo.GetForMerchant(ctx, merchant.ID)
}

// SubmitEnforcementAppeal validates the merchant-owned target and records the
// appeal with an immutable action event in one repository transaction.
func (s *merchantServiceImpl) SubmitEnforcementAppeal(ctx context.Context, userID string, input domain.MerchantEnforcementAppealRequest) (*domain.MerchantEnforcementAppeal, error) {
	merchant, err := s.requireOwnerMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	if s.enforcementRepo == nil {
		return nil, errors.New("konfigurasi merchant enforcement belum tersedia")
	}
	if _, err := uuid.Parse(strings.TrimSpace(input.EnforcementActionID)); err != nil {
		return nil, errors.New("enforcement_action_id tidak valid")
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if len([]rune(input.Reason)) < 10 || len([]rune(input.Reason)) > 2000 {
		return nil, errors.New("reason appeal harus 10-2000 karakter")
	}
	return s.enforcementRepo.SubmitAppeal(ctx, merchant.ID, input.EnforcementActionID, input.Reason)
}

// UpdateFoodDocs — FB-092 + ADR 003: update nomor + masa berlaku dokumen
// pangan. Patch semantics: hanya field yang diisi yang diperbarui; field yang
// tidak diisi dipertahankan dari data lama. SEMUA dokumen OPSIONAL (soft-gate)
// — validasi format hanya untuk nilai yang dikirim eksplisit di request ini.
func (s *merchantServiceImpl) UpdateFoodDocs(ctx context.Context, userID string, req domain.UpdateFoodDocsRequest) (*domain.Merchant, error) {
	m, err := s.requireOwnerMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Validasi hanya nilai yang dikirim eksplisit (nomor baru → format + expiry future).
	if req.HalalCertNumber != nil && *req.HalalCertNumber != "" {
		if err := validateHalalNumber(*req.HalalCertNumber); err != nil {
			return nil, err
		}
		if req.HalalExpiryDate == nil || *req.HalalExpiryDate == "" {
			return nil, errors.New("halal_expiry_date wajib diisi jika halal_cert_number diisi")
		}
		if err := validateFutureDate(*req.HalalExpiryDate, "halal_expiry_date"); err != nil {
			return nil, err
		}
	}
	if req.SppIrtNumber != nil && *req.SppIrtNumber != "" {
		if err := validateSppIrtNumber(*req.SppIrtNumber); err != nil {
			return nil, err
		}
		if req.SppIrtExpiryDate == nil || *req.SppIrtExpiryDate == "" {
			return nil, errors.New("spp_irt_expiry_date wajib diisi jika spp_irt_number diisi")
		}
		if err := validateFutureDate(*req.SppIrtExpiryDate, "spp_irt_expiry_date"); err != nil {
			return nil, err
		}
	}
	if req.BpomNumber != nil && *req.BpomNumber != "" {
		if err := validateBpomNumber(*req.BpomNumber); err != nil {
			return nil, err
		}
		if req.BpomExpiryDate == nil || *req.BpomExpiryDate == "" {
			return nil, errors.New("bpom_expiry_date wajib diisi jika bpom_number diisi")
		}
		if err := validateFutureDate(*req.BpomExpiryDate, "bpom_expiry_date"); err != nil {
			return nil, err
		}
	}
	if req.HalalStatus != nil {
		st := *req.HalalStatus
		if st != "non_halal" && st != "unknown" {
			return nil, errors.New("halal_status tidak valid (non_halal | unknown)")
		}
	}

	// Patch: gabungkan nilai lama + baru (request menang kalau diisi)
	merged := domain.UpdateFoodDocsRequest{
		HalalCertNumber:  m.HalalCertNumber,
		HalalExpiryDate:  m.HalalExpiryDate,
		SppIrtNumber:     m.SppIrtNumber,
		SppIrtExpiryDate: m.SppIrtExpiryDate,
		BpomNumber:       m.BpomNumber,
		BpomExpiryDate:   m.BpomExpiryDate,
		HalalStatus:      m.HalalStatusPtr(),
	}
	if req.HalalCertNumber != nil {
		merged.HalalCertNumber = req.HalalCertNumber
	}
	if req.HalalExpiryDate != nil {
		merged.HalalExpiryDate = req.HalalExpiryDate
	}
	if req.SppIrtNumber != nil {
		merged.SppIrtNumber = req.SppIrtNumber
	}
	if req.SppIrtExpiryDate != nil {
		merged.SppIrtExpiryDate = req.SppIrtExpiryDate
	}
	if req.BpomNumber != nil {
		merged.BpomNumber = req.BpomNumber
	}
	if req.BpomExpiryDate != nil {
		merged.BpomExpiryDate = req.BpomExpiryDate
	}
	if req.HalalStatus != nil {
		merged.HalalStatus = req.HalalStatus
	}

	docs, err := s.buildFoodDocs(&m, merged)
	if err != nil {
		return nil, err
	}
	if req.SertifikatHalalURL != nil && *req.SertifikatHalalURL != "" {
		docs = append(docs, domain.MerchantDocument{DocType: "sertifikat_halal", FileURL: *req.SertifikatHalalURL})
	}
	if req.SppIrtURL != nil && *req.SppIrtURL != "" {
		docs = append(docs, domain.MerchantDocument{DocType: "spp_irt", FileURL: *req.SppIrtURL})
	}
	if req.IzinEdarBPOMURL != nil && *req.IzinEdarBPOMURL != "" {
		docs = append(docs, domain.MerchantDocument{DocType: "izin_edar_bpom", FileURL: *req.IzinEdarBPOMURL})
	}

	if err := s.merchantRepo.UpdateFoodDocs(ctx, m, docs); err != nil {
		return nil, err
	}
	return s.merchantRepo.GetByID(ctx, m.ID)
}

// buildFoodDocs — validasi + pasang field dokumen pangan ke merchant,
// return list MerchantDocument bukti (hanya doc_type yang punya nomor).
// ADR 003: SEMUA dokumen opsional. halal_status dihitung otomatis:
//   - nomor + expiry valid                → halal_certified
//   - tanpa nomor valid, HalalStatus non_halal → non_halal (nomor dibersihkan)
//   - selain itu                          → unknown (nomor dibersihkan)
func (s *merchantServiceImpl) buildFoodDocs(m **domain.Merchant, req domain.UpdateFoodDocsRequest) ([]domain.MerchantDocument, error) {
	mm := *m
	docs := []domain.MerchantDocument{}

	hasHalal := req.HalalCertNumber != nil && *req.HalalCertNumber != ""
	if hasHalal {
		mm.HalalCertNumber = req.HalalCertNumber
		mm.HalalExpiryDate = req.HalalExpiryDate
		if req.SertifikatHalalURL != nil && *req.SertifikatHalalURL != "" {
			docs = append(docs, domain.MerchantDocument{DocType: "sertifikat_halal", FileURL: *req.SertifikatHalalURL})
		}
	}

	hasSpp := req.SppIrtNumber != nil && *req.SppIrtNumber != ""
	if hasSpp {
		mm.SppIrtNumber = req.SppIrtNumber
		mm.SppIrtExpiryDate = req.SppIrtExpiryDate
		if req.SppIrtURL != nil && *req.SppIrtURL != "" {
			docs = append(docs, domain.MerchantDocument{DocType: "spp_irt", FileURL: *req.SppIrtURL})
		}
	}

	hasBpom := req.BpomNumber != nil && *req.BpomNumber != ""
	if hasBpom {
		mm.BpomNumber = req.BpomNumber
		mm.BpomExpiryDate = req.BpomExpiryDate
		if req.IzinEdarBPOMURL != nil && *req.IzinEdarBPOMURL != "" {
			docs = append(docs, domain.MerchantDocument{DocType: "izin_edar_bpom", FileURL: *req.IzinEdarBPOMURL})
		}
	}

	// ADR 003: tentukan status halal (nomor valid menang atas deklarasi).
	status := "unknown"
	if hasHalal && halalExpiryFuture(req.HalalExpiryDate) {
		status = "halal_certified"
	} else if req.HalalStatus != nil && *req.HalalStatus == "non_halal" {
		status = "non_halal"
	}
	// Status selain certified tidak boleh menyimpan nomor halal (konsisten
	// dengan label): badge hilang → data sertifikat dibersihkan.
	if status != "halal_certified" {
		mm.HalalCertNumber = nil
		mm.HalalExpiryDate = nil
	}
	mm.HalalStatus = status
	*m = mm
	return docs, nil
}

// halalExpiryFuture — true kalau expiry sertifikat halal di masa depan.
func halalExpiryFuture(expiry *string) bool {
	if expiry == nil || *expiry == "" {
		return false
	}
	d, err := time.Parse("2006-01-02", strings.TrimSpace(*expiry))
	if err != nil {
		return false
	}
	return !d.Before(time.Now().UTC())
}

// validateHalalNumber — nomor sertifikat halal BPJPH (alfanumerik, ≥8 char,
// sering diawali "ID…").
func validateHalalNumber(n string) error {
	n = strings.TrimSpace(n)
	if len(n) < 8 || len(n) > 64 {
		return errors.New("format halal_cert_number tidak valid (8–64 karakter alfanumerik)")
	}
	for _, c := range n {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
			return errors.New("format halal_cert_number tidak valid (hanya huruf/angka/dash)")
		}
	}
	return nil
}

// validateSppIrtNumber — SPP-IRT wajib diawali "P-IRT" (PerBPOM 4/2024).
func validateSppIrtNumber(n string) error {
	n = strings.TrimSpace(n)
	if len(n) < 6 || len(n) > 64 {
		return errors.New("format spp_irt_number tidak valid")
	}
	if !strings.HasPrefix(strings.ToUpper(n), "P-IRT") {
		return errors.New("spp_irt_number harus diawali 'P-IRT' (contoh: P-IRT 1234567890123-2024)")
	}
	return nil
}

// validateBpomNumber — izin edar BPOM wajib diawali "MD" (pangan industri
// lokal) atau "ML" (impor), PerBPOM 4/2024.
func validateBpomNumber(n string) error {
	n = strings.TrimSpace(n)
	if len(n) < 5 || len(n) > 32 {
		return errors.New("format bpom_number tidak valid")
	}
	up := strings.ToUpper(n)
	if !strings.HasPrefix(up, "MD") && !strings.HasPrefix(up, "ML") {
		return errors.New("bpom_number harus diawali 'MD' atau 'ML' (contoh: MD 123456789012)")
	}
	return nil
}

// validateFutureDate — "YYYY-MM-DD" wajib valid & di masa depan.
func validateFutureDate(s, field string) error {
	d, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return fmt.Errorf("%s format tanggal tidak valid (YYYY-MM-DD)", field)
	}
	if d.Before(time.Now().UTC()) {
		return fmt.Errorf("%s tidak boleh di masa lalu", field)
	}
	return nil
}
