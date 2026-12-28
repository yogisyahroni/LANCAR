package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"tembus/merchant-service/internal/domain"
)

func (s *merchantServiceImpl) SetMenuItemAvailability(ctx context.Context, userID string, itemID string, available bool) (*domain.MenuItem, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	item, err := s.menuRepo.GetByID(ctx, itemID)
	if err != nil {
		return nil, err
	}
	if item == nil || item.MerchantID != m.ID {
		return nil, errors.New("menu item tidak ditemukan")
	}
	if available && item.ModerationStatus != "" && item.ModerationStatus != domain.MenuModerationApproved {
		return nil, errors.New("menu belum lolos moderasi")
	}
	if err := s.menuRepo.SetAvailability(ctx, itemID, m.ID, available); err != nil {
		return nil, err
	}
	return s.menuRepo.GetByID(ctx, itemID)
}

func (s *merchantServiceImpl) UpdateMenuInventory(ctx context.Context, userID string, itemID string, req domain.UpdateMenuInventoryRequest) (*domain.MenuItem, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	item, err := s.menuRepo.GetByID(ctx, itemID)
	if err != nil {
		return nil, err
	}
	if item == nil || item.MerchantID != m.ID {
		return nil, errors.New("menu item tidak ditemukan")
	}
	if req.StockQuantity != nil && *req.StockQuantity < 0 {
		return nil, errors.New("stok tidak boleh negatif")
	}
	if req.DailySalesLimit != nil && *req.DailySalesLimit < 0 {
		return nil, errors.New("batas penjualan harian tidak boleh negatif")
	}
	var resetAt *time.Time
	if req.DailySalesLimit != nil {
		nextDay := nextInventoryReset(time.Now())
		resetAt = &nextDay
	}
	if err := s.menuRepo.UpdateInventory(ctx, itemID, m.ID, req.StockQuantity, req.DailySalesLimit, resetAt); err != nil {
		return nil, err
	}
	return s.menuRepo.GetByID(ctx, itemID)
}

func nextInventoryReset(now time.Time) time.Time {
	now = now.In(time.Local)
	return time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
}

func (s *merchantServiceImpl) ListMenuItems(ctx context.Context, userID string, page, pageSize int) ([]*domain.MenuItem, int, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize
	items, err := s.menuRepo.ListByMerchant(ctx, m.ID, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.menuRepo.CountByMerchant(ctx, m.ID)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// GetMenuItemVariants — FB-108: grup varian + opsi menu item milik merchant.
func (s *merchantServiceImpl) GetMenuItemVariants(ctx context.Context, userID string, itemID string) ([]*domain.MenuItemVariant, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.menuRepo.GetVariantsByMenuItem(ctx, itemID, m.ID)
}

// ReplaceMenuItemVariants — FB-108: replace semua varian menu item.
// Validasi: nama wajib, opsi minimal 1, max_select >= min_select.
// Array kosong = hapus semua varian (kembali single-variant).
func (s *merchantServiceImpl) ReplaceMenuItemVariants(ctx context.Context, userID string, itemID string, req domain.ReplaceMenuItemVariantsRequest) ([]*domain.MenuItemVariant, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Normalisasi + validasi sebelum transaksi.
	groups := make([]*domain.MenuItemVariant, 0, len(req.Variants))
	seenNames := map[string]bool{}
	for _, g := range req.Variants {
		name := strings.TrimSpace(g.Nama)
		if name == "" {
			return nil, errors.New("nama varian wajib diisi")
		}
		if len(name) > 80 {
			return nil, errors.New("nama varian maksimal 80 karakter")
		}
		if seenNames[name] {
			return nil, fmt.Errorf("nama varian duplikat: %s", name)
		}
		seenNames[name] = true
		kind := strings.TrimSpace(g.Kind)
		if kind == "" {
			kind = domain.MenuVariantKindVariant
		}
		if kind != domain.MenuVariantKindVariant && kind != domain.MenuVariantKindModifier {
			return nil, fmt.Errorf("kind varian %q tidak valid", name)
		}
		if len(g.Options) == 0 {
			return nil, fmt.Errorf("varian %q minimal punya 1 opsi", name)
		}
		minSel, maxSel := g.MinSelect, g.MaxSelect
		if maxSel < 1 {
			maxSel = 1
		}
		if maxSel > 10 {
			maxSel = 10
		}
		if minSel < 0 {
			minSel = 0
		}
		if minSel > maxSel {
			return nil, fmt.Errorf("min_select tidak boleh melebihi max_select di varian %q", name)
		}
		if g.IsRequired && minSel == 0 {
			minSel = 1 // varian wajib = minimal pilih 1
		}
		if len(g.Options) > 10 {
			return nil, fmt.Errorf("varian %q maksimal 10 opsi", name)
		}

		opts := make([]domain.MenuItemVariantOption, 0, len(g.Options))
		seenOpts := map[string]bool{}
		for _, o := range g.Options {
			optName := strings.TrimSpace(o.Nama)
			if optName == "" {
				return nil, errors.New("nama opsi wajib diisi")
			}
			if len(optName) > 80 {
				return nil, errors.New("nama opsi maksimal 80 karakter")
			}
			if seenOpts[optName] {
				return nil, fmt.Errorf("nama opsi duplikat di varian %q: %s", name, optName)
			}
			seenOpts[optName] = true
			if o.PriceDelta < 0 {
				return nil, fmt.Errorf("harga tambahan opsi %q tidak boleh negatif", optName)
			}
			opts = append(opts, domain.MenuItemVariantOption{
				Nama:       optName,
				PriceDelta: o.PriceDelta,
			})
		}
		groups = append(groups, &domain.MenuItemVariant{
			Nama:       name,
			Kind:       kind,
			IsRequired: g.IsRequired,
			MinSelect:  minSel,
			MaxSelect:  maxSel,
			Options:    opts,
		})
	}

	if err := s.menuRepo.ReplaceVariants(ctx, itemID, m.ID, groups); err != nil {
		return nil, err
	}
	return s.menuRepo.GetVariantsByMenuItem(ctx, itemID, m.ID)
}
