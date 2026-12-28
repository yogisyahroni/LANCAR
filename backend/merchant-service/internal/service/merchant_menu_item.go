package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"tembus/merchant-service/internal/domain"

	"github.com/google/uuid"
)

func (s *merchantServiceImpl) CreateMenuItem(ctx context.Context, userID string, req domain.CreateMenuItemRequest) (*domain.MenuItem, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	if m.VerificationStatus != "approved" {
		return nil, errors.New("merchant belum disetujui")
	}
	req.Nama = strings.TrimSpace(req.Nama)
	if req.Nama == "" {
		return nil, errors.New("nama menu wajib diisi")
	}
	if req.Harga <= 0 {
		return nil, errors.New("harga harus lebih dari 0")
	}
	if req.PrepTimeMinutes <= 0 {
		req.PrepTimeMinutes = 15 // default prep time
	}
	if req.StockQuantity != nil && *req.StockQuantity < 0 {
		return nil, errors.New("stok tidak boleh negatif")
	}
	if req.DailySalesLimit != nil && *req.DailySalesLimit < 0 {
		return nil, errors.New("batas penjualan harian tidak boleh negatif")
	}
	category, err := s.resolveMenuCategory(ctx, m.ID, valueOrEmpty(req.CategoryID), req.Kategori)
	if err != nil {
		return nil, err
	}
	if category != nil {
		req.Kategori = category.Name
	}
	images, err := buildMenuImages(req.Images, req.Foto)
	if err != nil {
		return nil, err
	}
	schedules, err := buildMenuSchedules(req.Schedules)
	if err != nil {
		return nil, err
	}

	item := &domain.MenuItem{
		ID:               uuid.New().String(),
		MerchantID:       m.ID,
		Nama:             req.Nama,
		Harga:            req.Harga,
		Foto:             req.Foto,
		Deskripsi:        req.Deskripsi,
		Kategori:         strings.TrimSpace(req.Kategori),
		CategoryID:       categoryIDPtr(category),
		PrepTimeMinutes:  req.PrepTimeMinutes,
		IsAvailable:      false,
		Status:           domain.MenuItemStatusModerationPending,
		ModerationStatus: domain.MenuModerationPending,
		StockQuantity:    req.StockQuantity,
		DailySalesLimit:  req.DailySalesLimit,
		Images:           images,
		Schedules:        schedules,
	}
	if req.DailySalesLimit != nil {
		resetAt := nextInventoryReset(time.Now())
		item.SalesResetAt = &resetAt
	}
	if err := s.menuRepo.Create(ctx, item); err != nil {
		return nil, err
	}
	if s.governanceRepo != nil {
		if err := s.governanceRepo.ReplaceImages(ctx, item.ID, m.ID, images); err != nil {
			s.cleanupMenuItemAfterFailedCreate(ctx, item.ID, m.ID, "images", err)
			return nil, err
		}
		if err := s.governanceRepo.ReplaceSchedules(ctx, item.ID, m.ID, schedules); err != nil {
			s.cleanupMenuItemAfterFailedCreate(ctx, item.ID, m.ID, "schedules", err)
			return nil, err
		}
		return s.menuRepo.GetByID(ctx, item.ID)
	}
	return item, nil
}

func (s *merchantServiceImpl) UpdateMenuItem(ctx context.Context, userID string, itemID string, req domain.UpdateMenuItemRequest) (*domain.MenuItem, error) {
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

	if req.Nama != nil {
		item.Nama = *req.Nama
	}
	if req.Harga != nil {
		if *req.Harga <= 0 {
			return nil, errors.New("harga harus lebih dari 0")
		}
		item.Harga = *req.Harga
	}
	if req.Foto != nil {
		item.Foto = req.Foto
	}
	if req.Deskripsi != nil {
		item.Deskripsi = req.Deskripsi
	}
	if req.Kategori != nil {
		category, categoryErr := s.resolveMenuCategory(ctx, m.ID, "", *req.Kategori)
		if categoryErr != nil {
			return nil, categoryErr
		}
		item.Kategori = *req.Kategori
		item.CategoryID = categoryIDPtr(category)
	}
	if req.CategoryID != nil {
		category, categoryErr := s.resolveMenuCategory(ctx, m.ID, *req.CategoryID, "")
		if categoryErr != nil {
			return nil, categoryErr
		}
		item.CategoryID = categoryIDPtr(category)
		item.Kategori = category.Name
	}
	if req.PrepTimeMinutes != nil {
		item.PrepTimeMinutes = *req.PrepTimeMinutes
	}
	if req.IsAvailable != nil {
		if *req.IsAvailable && item.ModerationStatus != domain.MenuModerationApproved {
			return nil, errors.New("menu belum lolos moderasi")
		}
		item.IsAvailable = *req.IsAvailable
	}
	if req.Status != nil {
		status := strings.TrimSpace(*req.Status)
		if !validMenuLifecycleStatus(status) {
			return nil, errors.New("status menu tidak valid")
		}
		if (status == domain.MenuItemStatusActive || status == domain.MenuItemStatusScheduled) && item.ModerationStatus != domain.MenuModerationApproved {
			return nil, errors.New("menu belum lolos moderasi")
		}
		item.Status = status
	}
	if req.StockQuantity != nil {
		if *req.StockQuantity < 0 {
			return nil, errors.New("stok tidak boleh negatif")
		}
		item.StockQuantity = req.StockQuantity
	}
	if req.DailySalesLimit != nil {
		if *req.DailySalesLimit < 0 {
			return nil, errors.New("batas penjualan harian tidak boleh negatif")
		}
		item.DailySalesLimit = req.DailySalesLimit
		resetAt := nextInventoryReset(time.Now())
		item.SalesResetAt = &resetAt
	}
	var images []domain.MenuItemImage
	var schedules []domain.MenuItemSchedule
	if s.governanceRepo != nil {
		if req.Images != nil {
			images, err = buildMenuImages(*req.Images, item.Foto)
			if err != nil {
				return nil, err
			}
		}
		if req.Schedules != nil {
			schedules, err = buildMenuSchedules(*req.Schedules)
			if err != nil {
				return nil, err
			}
		}
	}

	if err := s.menuRepo.Update(ctx, item); err != nil {
		return nil, err
	}
	if s.governanceRepo != nil {
		if req.Images != nil {
			if err := s.governanceRepo.ReplaceImages(ctx, item.ID, m.ID, images); err != nil {
				return nil, err
			}
		}
		if req.Schedules != nil {
			if err := s.governanceRepo.ReplaceSchedules(ctx, item.ID, m.ID, schedules); err != nil {
				return nil, err
			}
		}
	}
	return s.menuRepo.GetByID(ctx, itemID)
}

func (s *merchantServiceImpl) DeleteMenuItem(ctx context.Context, userID string, itemID string) error {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return err
	}
	return s.menuRepo.Delete(ctx, itemID, m.ID)
}
