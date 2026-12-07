package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"tembus/merchant-service/internal/domain"

	"github.com/google/uuid"
)

// merchantServiceImpl — implementasi domain.MerchantService.
type merchantServiceImpl struct {
	merchantRepo    domain.MerchantRepository
	menuRepo        domain.MenuItemRepository
	orderRepo       domain.MerchantOrderRepository
	reportRepo      domain.MerchantReportRepository
	integrationRepo domain.MerchantIntegrationRepository
	accessRepo      domain.MerchantAccessRepository
	governanceRepo  domain.MenuGovernanceRepository
	enforcementRepo domain.MerchantEnforcementRepository
}

func NewMerchantService(mr domain.MerchantRepository, mi domain.MenuItemRepository, or domain.MerchantOrderRepository, rr domain.MerchantReportRepository, accessRepos ...domain.MerchantAccessRepository) domain.MerchantService {
	var ar domain.MerchantAccessRepository
	if len(accessRepos) > 0 {
		ar = accessRepos[0]
	}
	var er domain.MerchantEnforcementRepository
	if candidate, ok := mr.(domain.MerchantEnforcementRepository); ok {
		er = candidate
	}
	return &merchantServiceImpl{merchantRepo: mr, menuRepo: mi, orderRepo: or, reportRepo: rr, accessRepo: ar, enforcementRepo: er}
}

func NewMerchantServiceWithGovernance(mr domain.MerchantRepository, mi domain.MenuItemRepository, or domain.MerchantOrderRepository, rr domain.MerchantReportRepository, accessRepo domain.MerchantAccessRepository, governanceRepo domain.MenuGovernanceRepository, integrationRepos ...domain.MerchantIntegrationRepository) domain.MerchantService {
	var er domain.MerchantEnforcementRepository
	if candidate, ok := mr.(domain.MerchantEnforcementRepository); ok {
		er = candidate
	}
	var integrationRepo domain.MerchantIntegrationRepository
	if len(integrationRepos) > 0 {
		integrationRepo = integrationRepos[0]
	}
	return &merchantServiceImpl{merchantRepo: mr, menuRepo: mi, orderRepo: or, reportRepo: rr, integrationRepo: integrationRepo, accessRepo: accessRepo, governanceRepo: governanceRepo, enforcementRepo: er}
}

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

// UpdateBankAccount — FB-114: update rekening bank merchant untuk payout.
// Semua field wajib. Rekening baru → bank_account_verified di-reset false
// sampai admin approve (verifikasi ulang).
func (s *merchantServiceImpl) UpdateBankAccount(ctx context.Context, userID string, req domain.UpdateBankAccountRequest) (*domain.Merchant, error) {
	m, err := s.requireOwnerMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(req.IdempotencyKey)) < 12 {
		return nil, errors.New("idempotency_key minimal 12 karakter untuk rekening payout")
	}
	if err := s.requireApprovedHighRisk(ctx, userID, m.ID, req.ApprovalID, "bank_account"); err != nil {
		return nil, err
	}
	bankName := strings.TrimSpace(req.BankName)
	accountNumber := strings.TrimSpace(req.BankAccountNumber)
	accountHolder := strings.TrimSpace(req.BankAccountHolder)
	if bankName == "" || accountNumber == "" || accountHolder == "" {
		return nil, errors.New("bank_name, bank_account_number, dan bank_account_holder wajib diisi")
	}
	if len(accountNumber) < 5 || len(accountNumber) > 30 {
		return nil, errors.New("nomor rekening tidak valid (5-30 digit)")
	}
	// Rekening berubah? Kalau sama persis, jangan reset verifikasi.
	changed := m.BankName == nil || m.BankAccountNumber == nil ||
		bankName != *ptrOr(m.BankName, "") || accountNumber != *ptrOr(m.BankAccountNumber, "") ||
		accountHolder != *ptrOr(m.BankAccountHolder, "")
	if err := s.merchantRepo.UpdateBankAccount(ctx, m.ID, domain.UpdateBankAccountRequest{
		BankName:          bankName,
		BankAccountNumber: accountNumber,
		BankAccountHolder: accountHolder,
		RekeningBankURL:   req.RekeningBankURL,
	}, changed); err != nil {
		return nil, err
	}
	return s.merchantRepo.GetByID(ctx, m.ID)
}

// ptrOr — helper kecil: return isi pointer atau fallback string.
func ptrOr(p *string, fallback string) *string {
	if p == nil {
		return &fallback
	}
	return p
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

// requireMerchant memastikan user punya merchant & return merchant-nya.
func (s *merchantServiceImpl) requireMerchant(ctx context.Context, userID string) (*domain.Merchant, error) {
	m, err := s.merchantRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if m != nil {
		return m, nil
	}
	if s.accessRepo == nil {
		return nil, errors.New("merchant belum terdaftar")
	}
	access := domain.MerchantAccessFromContext(ctx)
	if access.SessionToken == "" || access.BranchID == "" || access.DeviceID == "" {
		return nil, errors.New("merchant session, branch, dan device wajib diisi untuk staff")
	}
	session, err := s.accessRepo.AuthorizeDeviceSession(ctx, domain.MerchantSessionAuthorization{
		UserID: userID, MerchantID: "", BranchID: access.BranchID, DeviceID: access.DeviceID,
		SessionToken: access.SessionToken, RequiredPermission: access.RequiredPermission,
	})
	if err != nil {
		return nil, err
	}
	return s.merchantRepo.GetByID(ctx, session.MerchantID)
}

func (s *merchantServiceImpl) requireOwnerMerchant(ctx context.Context, userID string) (*domain.Merchant, error) {
	m, err := s.merchantRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("merchant tidak ditemukan — daftar dulu")
	}
	return m, nil
}

// requireOperationalManager allows the business owner or an active manager
// staff member with a valid branch/device session to control outlet state.
// Cashier, kitchen, finance and marketing users may still read the portal or
// perform their own scoped capabilities, but cannot silently change whether an
// outlet accepts work.
func (s *merchantServiceImpl) requireOperationalManager(ctx context.Context, userID string) (*domain.Merchant, error) {
	m, err := s.merchantRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if m != nil {
		return m, nil
	}
	if s.accessRepo == nil {
		return nil, errors.New("merchant access repository not wired")
	}
	access := domain.MerchantAccessFromContext(ctx)
	if strings.TrimSpace(access.SessionToken) == "" || strings.TrimSpace(access.BranchID) == "" || strings.TrimSpace(access.DeviceID) == "" {
		return nil, errors.New("merchant session, branch, dan device wajib diisi untuk staff")
	}
	session, err := s.accessRepo.AuthorizeDeviceSession(ctx, domain.MerchantSessionAuthorization{
		UserID:             userID,
		BranchID:           access.BranchID,
		DeviceID:           access.DeviceID,
		SessionToken:       access.SessionToken,
		RequiredPermission: domain.PermViewStore,
	})
	if err != nil {
		return nil, err
	}
	if domain.NormalizeStaffRole(session.EffectiveRole) != domain.StaffRoleManager {
		return nil, errors.New("hanya owner atau manager outlet yang boleh mengubah status operasional")
	}
	merchant, err := s.merchantRepo.GetByID(ctx, session.MerchantID)
	if err != nil {
		return nil, err
	}
	if merchant == nil {
		return nil, errors.New("merchant tidak ditemukan")
	}
	return merchant, nil
}

func (s *merchantServiceImpl) requireApprovedHighRisk(ctx context.Context, userID, merchantID, approvalID, changeType string) error {
	if s.accessRepo == nil {
		return errors.New("high-risk approval repository not wired")
	}
	if strings.TrimSpace(approvalID) == "" {
		return errors.New("approval_id wajib untuk perubahan high-risk")
	}
	return s.accessRepo.ValidateApprovedSecurityApproval(ctx, merchantID, userID, approvalID, changeType)
}

// ─────────────────────────────────────────────
// Menu
// ─────────────────────────────────────────────

