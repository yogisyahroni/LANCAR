package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
)

type insuranceService struct {
	insuranceRepo domain.InsuranceRepository
	notifService  domain.NotificationService
	configRepo    domain.ConfigRepository
}

func NewInsuranceService(insuranceRepo domain.InsuranceRepository, notifService domain.NotificationService, configRepo domain.ConfigRepository) domain.InsuranceService {
	return &insuranceService{
		insuranceRepo: insuranceRepo,
		notifService:  notifService,
		configRepo:    configRepo,
	}
}

func (s *insuranceService) EnrollBPJSTK(ctx context.Context, courierID uuid.UUID) (*domain.CourierInsurance, error) {
	validFrom := time.Now()
	providerName := strings.TrimSpace(os.Getenv("BPJS_TK_PROVIDER_NAME"))
	if providerName == "" {
		providerName = "bpjs_ketenagakerjaan"
	}

	coverageIDR := s.configRepo.GetIntConfig(ctx, "bpjstk_coverage_idr", 50000000)
	// L8 / PP 50/2025: seluruh ANGKA tarif dibaca dari system_configs, bukan dari
	// konstanta. Admin dapat mengubahnya lewat PATCH /admin/settings/:key, termasuk
	// mengakhiri periode keringanan lebih awal atau memperpanjangnya. Default di
	// kode hanya dipakai bila baris config belum ada.
	//
	// Bila config berisi angka yang mustahil, pendaftaran GAGAL — bukan diam-diam
	// kembali ke default. Konfigurasi yang tampak berlaku tetapi diabaikan akan
	// membuat operator mengira tarifnya sudah berubah.
	rates, ratesErr := domain.LoadBPJSRates(ctx, s.configRepo)
	if ratesErr != nil {
		return nil, fmt.Errorf("BPJS rates are not usable: %w", ratesErr)
	}

	// Yang dikonfigurasi adalah PENGHASILAN BULANAN yang dilaporkan, bukan dasar
	// potongnya. Dasar potong dipilih dari tabel lapisan BPJS, karena peraturan
	// memotong persentase dari dasar lapisan — bukan dari upah persis. Memakai
	// upah mentah menghasilkan Rp11.000 di tempat BPJS menagih Rp12.000.
	//
	// Dengan default 1.200.000 perilakunya tidak berubah: angka itu memang jatuh di
	// lapisan yang dasarnya 1.200.000. Perubahan ini membuat tabel lapisan benar-
	// benar dipakai, bukan sekadar tersedia.
	reportedEarningsIDR := s.configRepo.GetIntConfig(ctx, "bpjstk_earnings_base_idr", 1_200_000)
	reliefActive := rates.ReliefAppliesTo(time.Now().Format("2006-01"))
	calcJKK, calcJKM, resolvedBaseIDR, tierOK := rates.ContributionForEarnings(reportedEarningsIDR, reliefActive)
	if !tierOK {
		return nil, fmt.Errorf("penghasilan bulanan %d tidak masuk lapisan BPJS mana pun", reportedEarningsIDR)
	}
	_ = resolvedBaseIDR
	calcTotal := calcJKK + calcJKM

	// Total TIDAK boleh punya kunci config sendiri.
	//
	// Sebelumnya ada `bpjstk_premium_monthly_idr` dengan nilai lama 16.800. Karena
	// config selalu menang atas hasil hitungan, perhitungan PP 50/2025 tidak pernah
	// terpakai: DB berisi 16.800 sementara tarif JKK 1% + JKM 6.800 dengan
	// keringanan 50% menghasilkan 9.400. Angka lama itu adalah hardcode yang
	// berpindah ke database — tetap satu angka, tetap tidak bisa diturunkan dari
	// tarif, dan tetap salah ketika periode keringanan berganti.
	//
	// Sekarang hanya TARIF yang menjadi konfigurasi (persen JKK, rupiah JKM,
	// persen keringanan, jendela bulan). Total dan pembagiannya DITURUNKAN dari
	// situ, sehingga mustahil ada dua sumber kebenaran untuk angka yang sama.
	premiumMonthlyIDR := calcTotal

	// Porsi kurir adalah angka kebijakan (siapa menanggung berapa), bukan hasil
	// perhitungan tarif, jadi ia wajar dikonfigurasi. Dibatasi agar tidak melebihi
	// total: porsi di atas total berarti perusahaan menagih kurir lebih besar
	// daripada iurannya sendiri.
	courierShareIDR := s.configRepo.GetIntConfig(ctx, "bpjstk_courier_share_idr", calcTotal)
	if courierShareIDR < 0 || courierShareIDR > premiumMonthlyIDR {
		return nil, fmt.Errorf("bpjstk_courier_share_idr (%d) must be between 0 and the monthly premium (%d)",
			courierShareIDR, premiumMonthlyIDR)
	}
	// Bagian perusahaan adalah selisih, bukan angka terpisah: dengan begitu
	// iuran total selalu sama dengan jumlah kedua bagian, bahkan ketika tarif
	// berubah karena periode keringanan berganti.
	companyShareIDR := premiumMonthlyIDR - courierShareIDR

	ins := &domain.CourierInsurance{
		CourierID:         courierID,
		Type:              "bpjs_tk",
		Provider:          providerName,
		PolicyNumber:      "",
		CoverageIDR:       coverageIDR,
		PremiumMonthlyIDR: premiumMonthlyIDR,
		CompanyShareIDR:   companyShareIDR,
		CourierShareIDR:   courierShareIDR,
		Status:            domain.InsuranceStatusPendingProviderActivation,
		ValidFrom:         validFrom,
		ValidUntil:        nil,
	}

	err := s.insuranceRepo.CreateCourierInsurance(ctx, ins)
	if err != nil {
		return nil, fmt.Errorf("failed to enroll BPJS TK: %w", err)
	}

	return ins, nil
}

func (s *insuranceService) CalculateOrderPremium(ctx context.Context, declaredValue int) (int, int) {
	premiumRate := s.configRepo.GetFloatConfig(ctx, "insurance_premium_rate", 0.002)
	minPremium := s.configRepo.GetIntConfig(ctx, "insurance_min_premium", 1000)

	premiumMoney, err := domain.LegacyIDR(int64(declaredValue)).MultiplyFloatRate(premiumRate)
	premium := 0
	if err == nil {
		premium = int(premiumMoney.AmountMinor)
	}
	if premium < minPremium {
		premium = minPremium
	}

	maxCoverage := s.configRepo.GetIntConfig(ctx, "insurance_max_coverage_idr", 10000000)

	// Coverage limit is 100% of declared value, capped at maxCoverage
	coverageLimit := declaredValue
	if coverageLimit > maxCoverage {
		coverageLimit = maxCoverage
	}

	return premium, coverageLimit
}

func (s *insuranceService) CreateOrderInsurance(ctx context.Context, orderID uuid.UUID, declaredValue int) (*domain.OrderInsurance, error) {
	if declaredValue <= 0 {
		return nil, fmt.Errorf("%w: declared value must be positive", domain.ErrInsuranceClaimInvalid)
	}
	premium, coverageLimit := s.CalculateOrderPremium(ctx, declaredValue)

	ins := &domain.OrderInsurance{
		OrderID:       orderID,
		DeclaredValue: declaredValue,
		PremiumFee:    premium,
		CoverageLimit: coverageLimit,
		Status:        domain.InsuranceStatusPendingProviderActivation,
		Provider:      s.orderInsuranceProviderName(ctx),
	}

	err := s.insuranceRepo.CreateOrderInsurance(ctx, ins)
	if err != nil {
		return nil, fmt.Errorf("failed to create order insurance: %w", err)
	}

	return ins, nil
}

func (s *insuranceService) SubmitOrderInsuranceClaim(ctx context.Context, orderID, claimantID uuid.UUID, reason string, claimedAmount int, evidenceURLs json.RawMessage) (*domain.OrderInsuranceClaim, error) {
	if orderID == uuid.Nil || claimantID == uuid.Nil || strings.TrimSpace(reason) == "" || claimedAmount <= 0 {
		return nil, fmt.Errorf("%w: order, claimant, reason, and positive claimed amount are required", domain.ErrInsuranceClaimInvalid)
	}

	insurance, err := s.insuranceRepo.GetOrderInsuranceForCustomer(ctx, orderID, claimantID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrOrderInsuranceNotFound
		}
		return nil, fmt.Errorf("failed to load order insurance: %w", err)
	}
	if insurance == nil {
		return nil, domain.ErrOrderInsuranceNotFound
	}
	if insurance.Status != domain.InsuranceStatusActive && insurance.Status != domain.InsuranceStatusPendingProviderActivation {
		return nil, fmt.Errorf("%w: insurance status %q cannot accept a claim", domain.ErrInsuranceClaimInvalid, insurance.Status)
	}
	if claimedAmount > insurance.CoverageLimit {
		return nil, fmt.Errorf("%w: claimed amount exceeds coverage limit", domain.ErrInsuranceClaimInvalid)
	}
	if len(evidenceURLs) == 0 {
		evidenceURLs = json.RawMessage("[]")
	}

	claim := &domain.OrderInsuranceClaim{
		ID:               uuid.New(),
		OrderInsuranceID: insurance.ID,
		OrderID:          orderID,
		ClaimantID:       claimantID,
		Reason:           strings.TrimSpace(reason),
		ClaimedAmount:    claimedAmount,
		EvidenceURLs:     evidenceURLs,
		Status:           domain.InsuranceClaimStatusSubmitted,
	}
	if err := s.insuranceRepo.CreateOrderInsuranceClaim(ctx, claim); err != nil {
		if errors.Is(err, domain.ErrInsuranceClaimExists) {
			return nil, err
		}
		return nil, fmt.Errorf("failed to submit insurance claim: %w", err)
	}
	return claim, nil
}

func (s *insuranceService) GetOrderInsuranceClaim(ctx context.Context, orderID, claimantID uuid.UUID) (*domain.OrderInsuranceClaim, error) {
	claim, err := s.insuranceRepo.GetOrderInsuranceClaim(ctx, orderID, claimantID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrInsuranceClaimNotFound
		}
		return nil, fmt.Errorf("failed to get insurance claim: %w", err)
	}
	return claim, nil
}

func ValidateInsuranceEvidenceURLs(evidenceURLs []string) (json.RawMessage, error) {
	if len(evidenceURLs) > 5 {
		return nil, fmt.Errorf("%w: at most five evidence URLs are allowed", domain.ErrInsuranceClaimInvalid)
	}
	clean := make([]string, 0, len(evidenceURLs))
	for _, raw := range evidenceURLs {
		value := strings.TrimSpace(raw)
		u, err := url.Parse(value)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("%w: evidence URLs must be absolute http(s) URLs", domain.ErrInsuranceClaimInvalid)
		}
		clean = append(clean, value)
	}
	encoded, err := json.Marshal(clean)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid evidence URLs", domain.ErrInsuranceClaimInvalid)
	}
	return encoded, nil
}

// orderInsuranceProviderName resolves the provider recorded on a policy.
//
// Config first, then the environment: only config can be changed by an admin
// without a deploy, so it must win. When neither is set the honest answer is
// "activation pending", not an invented provider name.
func (s *insuranceService) orderInsuranceProviderName(ctx context.Context) string {
	return domain.ResolveOrderInsuranceProviderName(
		ctx, s.configRepo, os.Getenv("ORDER_INSURANCE_PROVIDER_NAME"))
}

func (s *insuranceService) ProcessInsuranceReminders(ctx context.Context) error {
	// Jadwal pengingat adalah kebijakan operasional, bukan sifat sistem: kapan
	// pengemudi diingatkan menentukan apakah ia sempat memperpanjang. Karena itu ia
	// dibaca dari konfigurasi, bukan ditanam sebagai literal.
	reminderDays, daysErr := domain.LoadInsuranceReminderDays(ctx, s.configRepo)
	if daysErr != nil {
		// Gagal membaca jadwal tidak boleh diam-diam memakai angka lain: pengingat
		// yang dikirim pada hari yang salah sama buruknya dengan tidak dikirim.
		return fmt.Errorf("insurance reminder schedule is not usable: %w", daysErr)
	}

	for _, days := range reminderDays {
		expiring, err := s.insuranceRepo.GetExpiringCourierInsurances(ctx, days)
		if err != nil {
			return fmt.Errorf("failed to get expiring insurances for %d days: %w", days, err)
		}

		for _, ins := range expiring {
			msg := fmt.Sprintf("Asuransi %s Anda akan kedaluwarsa dalam %d hari. Pastikan saldo cukup untuk perpanjangan otomatis.", ins.Provider, days)

			// Send notification
			_ = s.notifService.Send(ctx, domain.NotificationRequest{
				UserID:  ins.CourierID.String(),
				Title:   "Reminder Perpanjangan Asuransi",
				Message: msg,
				Channel: domain.ChannelPush,
			})
		}
	}

	return nil
}
