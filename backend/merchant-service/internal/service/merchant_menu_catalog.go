package service

import (
	"context"
	"errors"
	"strings"

	"tembus/merchant-service/internal/domain"

	"github.com/google/uuid"
)

func (s *merchantServiceImpl) GetCatalogReadiness(ctx context.Context, userID string) (*domain.CatalogReadiness, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	governance, err := s.requireMenuGovernance()
	if err != nil {
		return nil, err
	}
	return governance.GetCatalogReadiness(ctx, m.ID)
}

func (s *merchantServiceImpl) ListCatalogPublications(ctx context.Context, userID string, limit int) ([]*domain.CatalogPublication, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	governance, err := s.requireMenuGovernance()
	if err != nil {
		return nil, err
	}
	if limit < 1 || limit > 50 {
		limit = 20
	}
	return governance.ListCatalogPublications(ctx, m.ID, limit)
}

func (s *merchantServiceImpl) PublishCatalog(ctx context.Context, userID, idempotencyKey string, expectedCatalogVersion *int64) (*domain.CatalogPublication, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	governance, err := s.requireMenuGovernance()
	if err != nil {
		return nil, err
	}
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" {
		return nil, errors.New("Idempotency-Key wajib diisi untuk publikasi katalog")
	}
	return governance.PublishCatalog(ctx, m.ID, userID, idempotencyKey, expectedCatalogVersion)
}

func (s *merchantServiceImpl) RollbackCatalog(ctx context.Context, userID, idempotencyKey string, targetPublicationVersion int64) (*domain.CatalogPublication, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	governance, err := s.requireMenuGovernance()
	if err != nil {
		return nil, err
	}
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" {
		return nil, errors.New("Idempotency-Key wajib diisi untuk rollback katalog")
	}
	if targetPublicationVersion <= 0 {
		return nil, errors.New("publication_version tujuan tidak valid")
	}
	return governance.RollbackCatalog(ctx, m.ID, userID, idempotencyKey, targetPublicationVersion)
}

func (s *merchantServiceImpl) CreateMenuCategory(ctx context.Context, userID string, req domain.CreateMenuCategoryRequest) (*domain.MenuCategory, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 80 {
		return nil, errors.New("nama kategori wajib diisi dan maksimal 80 karakter")
	}
	if req.SortOrder < 0 {
		return nil, errors.New("sort_order kategori tidak boleh negatif")
	}
	governance, err := s.requireMenuGovernance()
	if err != nil {
		return nil, err
	}
	category := &domain.MenuCategory{ID: uuid.New().String(), MerchantID: m.ID, Name: name, Slug: slugifyMenuCategory(name), SortOrder: req.SortOrder, Status: "active"}
	if category.Slug == "" {
		return nil, errors.New("nama kategori tidak valid")
	}
	if err := governance.CreateCategory(ctx, category); err != nil {
		return nil, err
	}
	return category, nil
}

func (s *merchantServiceImpl) ListMenuCategories(ctx context.Context, userID string) ([]*domain.MenuCategory, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	governance, err := s.requireMenuGovernance()
	if err != nil {
		return nil, err
	}
	return governance.ListCategories(ctx, m.ID)
}

func (s *merchantServiceImpl) UpdateMenuCategory(ctx context.Context, userID, categoryID string, req domain.UpdateMenuCategoryRequest) (*domain.MenuCategory, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	if _, err := uuid.Parse(categoryID); err != nil {
		return nil, errors.New("category_id tidak valid")
	}
	if req.Name != nil && (strings.TrimSpace(*req.Name) == "" || len(strings.TrimSpace(*req.Name)) > 80) {
		return nil, errors.New("nama kategori maksimal 80 karakter")
	}
	if req.SortOrder != nil && *req.SortOrder < 0 {
		return nil, errors.New("sort_order kategori tidak boleh negatif")
	}
	if req.Status != nil && *req.Status != "active" && *req.Status != "archived" {
		return nil, errors.New("status kategori tidak valid")
	}
	governance, err := s.requireMenuGovernance()
	if err != nil {
		return nil, err
	}
	categories, err := governance.ListCategories(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	var category *domain.MenuCategory
	for _, existing := range categories {
		if existing.ID == categoryID {
			copy := *existing
			category = &copy
			break
		}
	}
	if category == nil {
		return nil, errors.New("kategori tidak ditemukan")
	}
	if req.Name != nil {
		category.Name = strings.TrimSpace(*req.Name)
		category.Slug = slugifyMenuCategory(category.Name)
		if category.Slug == "" {
			return nil, errors.New("nama kategori tidak valid")
		}
	}
	if req.SortOrder != nil {
		category.SortOrder = *req.SortOrder
	}
	if req.Status != nil {
		category.Status = *req.Status
	}
	if err := governance.UpdateCategory(ctx, category); err != nil {
		return nil, err
	}
	return category, nil
}

func (s *merchantServiceImpl) ModerateMenuItem(ctx context.Context, actorID, actorRole, itemID string, req domain.ModerateMenuItemRequest) (*domain.MenuItem, error) {
	if _, err := uuid.Parse(actorID); err != nil {
		return nil, errors.New("actor_id tidak valid")
	}
	if _, err := uuid.Parse(itemID); err != nil {
		return nil, errors.New("menu item id tidak valid")
	}
	if actorRole != "super_admin" && actorRole != "ops_admin" && actorRole != "ops_security" && actorRole != "admin" {
		return nil, errors.New("role tidak berwenang memoderasi menu")
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status != domain.MenuModerationApproved && status != domain.MenuModerationRejected {
		return nil, errors.New("status moderasi harus approved atau rejected")
	}
	governance, err := s.requireMenuGovernance()
	if err != nil {
		return nil, err
	}
	if err := governance.SetModerationStatus(ctx, itemID, status, actorID, actorRole, strings.TrimSpace(req.Reason)); err != nil {
		return nil, err
	}
	return s.menuRepo.GetByID(ctx, itemID)
}
