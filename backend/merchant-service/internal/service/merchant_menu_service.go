package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"tembus/merchant-service/internal/domain"

	"github.com/google/uuid"
)

// cleanupMenuItemAfterFailedCreate membuang item menu yang baru dibuat ketika
// penyiapan turunannya (gambar/jadwal) gagal, sehingga tidak ada item yatim.
//
// Error asli dari penyiapan turunan tetap yang dikembalikan pemanggil; kegagalan
// pembersihan TIDAK menggantikannya, karena penyebab utama kegagalan justru yang
// paling berguna bagi pemanggil. Tetapi kegagalan pembersihan juga tidak boleh
// hilang: bila delete gagal, item setengah jadi tetap ada di database tanpa ada
// yang mengetahuinya, dan itu yang dicatat di sini.
func (s *merchantServiceImpl) cleanupMenuItemAfterFailedCreate(
	ctx context.Context, itemID string, merchantID string, stage string, cause error,
) {
	if err := s.menuRepo.Delete(ctx, itemID, merchantID); err != nil {
		slog.ErrorContext(ctx, "menu item left behind after failed create",
			"menu_item_id", itemID,
			"merchant_id", merchantID,
			"failed_stage", stage,
			"cause", cause,
			"cleanup_error", err)
	}
}

func (s *merchantServiceImpl) requireMenuGovernance() (domain.MenuGovernanceRepository, error) {
	if s.governanceRepo == nil {
		return nil, errors.New("menu governance repository not wired")
	}
	return s.governanceRepo, nil
}

func (s *merchantServiceImpl) requireMenuOutletOverrideRepository() (domain.MenuItemOutletOverrideRepository, error) {
	repository, ok := s.menuRepo.(domain.MenuItemOutletOverrideRepository)
	if !ok || repository == nil {
		return nil, errors.New("menu outlet override repository not wired")
	}
	return repository, nil
}

// resolveMenuOutletScope resolves the tenant and verifies the target outlet.
// Owners may manage any outlet in their tenant; staff must present the same
// server-issued session/device context that protects normal menu mutations.
func (s *merchantServiceImpl) resolveMenuOutletScope(ctx context.Context, userID, branchID string) (*domain.Merchant, string, error) {
	branchID = strings.TrimSpace(branchID)
	owner, err := s.merchantRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	if owner != nil {
		if branchID != "" {
			if s.accessRepo == nil {
				return nil, "", errors.New("merchant access repository not wired")
			}
			branch, branchErr := s.accessRepo.GetBranch(ctx, owner.ID, branchID)
			if branchErr != nil {
				return nil, "", branchErr
			}
			if branch == nil || !branch.IsActive {
				return nil, "", errors.New("outlet tidak ditemukan atau tidak aktif")
			}
		}
		return owner, branchID, nil
	}

	if s.accessRepo == nil {
		return nil, "", errors.New("merchant belum terdaftar")
	}
	access := domain.MerchantAccessFromContext(ctx)
	if branchID == "" {
		branchID = strings.TrimSpace(access.BranchID)
	}
	if strings.TrimSpace(access.SessionToken) == "" || branchID == "" || strings.TrimSpace(access.DeviceID) == "" {
		return nil, "", errors.New("merchant session, branch, dan device wajib diisi untuk staff")
	}
	session, err := s.accessRepo.AuthorizeDeviceSession(ctx, domain.MerchantSessionAuthorization{
		UserID:             userID,
		BranchID:           branchID,
		DeviceID:           access.DeviceID,
		SessionToken:       access.SessionToken,
		RequiredPermission: domain.PermManageMenu,
	})
	if err != nil {
		return nil, "", err
	}
	merchant, err := s.merchantRepo.GetByID(ctx, session.MerchantID)
	if err != nil {
		return nil, "", err
	}
	if merchant == nil {
		return nil, "", errors.New("merchant tidak ditemukan")
	}
	return merchant, branchID, nil
}

func slugifyMenuCategory(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func (s *merchantServiceImpl) resolveMenuCategory(ctx context.Context, merchantID, categoryID, name string) (*domain.MenuCategory, error) {
	governance, err := s.requireMenuGovernance()
	if err != nil {
		// Unit callers using the pre-governance constructor retain the legacy
		// kategori projection; the production wiring always has this repo.
		return nil, nil
	}
	name = strings.TrimSpace(name)
	if name == "" && categoryID == "" {
		name = "Umum"
	}
	categories, err := governance.ListCategories(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	for _, category := range categories {
		if categoryID != "" && category.ID == categoryID {
			if category.Status != "active" {
				return nil, errors.New("kategori sedang diarsipkan")
			}
			return category, nil
		}
		if categoryID == "" && strings.EqualFold(category.Name, name) {
			if category.Status != "active" {
				return nil, errors.New("kategori sedang diarsipkan")
			}
			return category, nil
		}
	}
	if categoryID != "" {
		return nil, errors.New("kategori tidak ditemukan atau bukan milik merchant")
	}
	slug := slugifyMenuCategory(name)
	if slug == "" {
		return nil, errors.New("kategori tidak valid")
	}
	category := &domain.MenuCategory{ID: uuid.New().String(), MerchantID: merchantID, Name: name, Slug: slug}
	if err := governance.CreateCategory(ctx, category); err != nil {
		return nil, err
	}
	return category, nil
}

func validateMenuImageInput(input domain.MenuItemImageInput) error {
	value := strings.TrimSpace(input.URL)
	if value == "" || len(value) > 2048 {
		return errors.New("url gambar wajib diisi dan maksimal 2048 karakter")
	}
	if strings.HasPrefix(value, "/") {
		return nil
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New("url gambar harus berupa http(s) atau path publik")
	}
	return nil
}

func buildMenuImages(inputs []domain.MenuItemImageInput, fallback *string) ([]domain.MenuItemImage, error) {
	if len(inputs) == 0 && fallback != nil && strings.TrimSpace(*fallback) != "" {
		inputs = []domain.MenuItemImageInput{{URL: strings.TrimSpace(*fallback), IsPrimary: true}}
	}
	images := make([]domain.MenuItemImage, 0, len(inputs))
	primary := -1
	for index, input := range inputs {
		if err := validateMenuImageInput(input); err != nil {
			return nil, err
		}
		if input.IsPrimary {
			if primary >= 0 {
				return nil, errors.New("hanya satu gambar menu yang boleh menjadi primary")
			}
			primary = index
		}
		images = append(images, domain.MenuItemImage{URL: strings.TrimSpace(input.URL), AltText: strings.TrimSpace(input.AltText), SortOrder: index, IsPrimary: input.IsPrimary})
	}
	if len(images) > 0 && primary < 0 {
		images[0].IsPrimary = true
	}
	return images, nil
}

func buildMenuSchedules(inputs []domain.MenuItemScheduleInput) ([]domain.MenuItemSchedule, error) {
	schedules := make([]domain.MenuItemSchedule, 0, len(inputs))
	seen := map[string]bool{}
	for _, input := range inputs {
		if input.Weekday < 0 || input.Weekday > 6 {
			return nil, errors.New("weekday jadwal menu harus 0 sampai 6")
		}
		start := strings.TrimSpace(input.StartsAt)
		end := strings.TrimSpace(input.EndsAt)
		if _, err := time.Parse("15:04", start); err != nil {
			return nil, errors.New("starts_at jadwal menu harus HH:MM")
		}
		if _, err := time.Parse("15:04", end); err != nil || start == end {
			return nil, errors.New("ends_at jadwal menu harus HH:MM dan berbeda dari starts_at")
		}
		active := true
		if input.IsActive != nil {
			active = *input.IsActive
		}
		key := fmt.Sprintf("%d/%s/%s", input.Weekday, start, end)
		if seen[key] {
			return nil, fmt.Errorf("jadwal menu duplikat: %s", key)
		}
		seen[key] = true
		schedules = append(schedules, domain.MenuItemSchedule{Weekday: input.Weekday, StartsAt: start, EndsAt: end, IsActive: active})
	}
	return schedules, nil
}

func validMenuLifecycleStatus(status string) bool {
	switch status {
	case domain.MenuItemStatusDraft, domain.MenuItemStatusActive, domain.MenuItemStatusSoldOut,
		domain.MenuItemStatusScheduled, domain.MenuItemStatusArchived:
		return true
	default:
		return false
	}
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func categoryIDPtr(category *domain.MenuCategory) *string {
	if category == nil {
		return nil
	}
	return &category.ID
}

// ─────────────────────────────────────────────
// Order Action (FOOD-BIKE-017/021)
// ─────────────────────────────────────────────

// AcceptOrder: merchant menyetujui order food. Status → preparing,
// merchant_accepted_at = NOW(). Order harus milik merchant & status pending_merchant.
