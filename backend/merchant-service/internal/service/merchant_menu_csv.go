package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"tembus/merchant-service/internal/domain"

	"github.com/google/uuid"
)

func (s *merchantServiceImpl) ImportMenuCSV(ctx context.Context, userID, idempotencyKey string, content []byte) (*domain.BulkMenuImportResult, error) {
	return s.importMenuCSV(ctx, userID, idempotencyKey, content, false)
}

func (s *merchantServiceImpl) PreviewMenuCSV(ctx context.Context, userID, idempotencyKey string, content []byte) (*domain.BulkMenuImportResult, error) {
	return s.importMenuCSV(ctx, userID, idempotencyKey, content, true)
}

func (s *merchantServiceImpl) importMenuCSV(ctx context.Context, userID, idempotencyKey string, content []byte, preview bool) (*domain.BulkMenuImportResult, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	if m.VerificationStatus != "approved" {
		return nil, errors.New("merchant belum disetujui")
	}
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if len(idempotencyKey) < 12 || len(idempotencyKey) > 200 {
		return nil, errors.New("Idempotency-Key wajib 12-200 karakter")
	}
	if len(content) == 0 || len(content) > 5*1024*1024 {
		return nil, errors.New("file CSV wajib diisi dan maksimal 5MB")
	}
	governance, err := s.requireMenuGovernance()
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(content)
	requestHash := fmt.Sprintf("%x", digest[:])
	var record *domain.CatalogImportRecord
	if preview {
		record = &domain.CatalogImportRecord{ID: "preview-" + uuid.NewString()}
	} else {
		var created bool
		record, created, err = governance.StartCatalogImport(ctx, m.ID, idempotencyKey, requestHash)
		if err != nil {
			return nil, err
		}
		if !created {
			if record.RequestHash != requestHash {
				return nil, errors.New("Idempotency-Key sudah dipakai untuk payload CSV berbeda")
			}
			if record.Status == "completed" || record.Status == "rejected" {
				return &record.Result, nil
			}
			if record.Status == "failed" {
				return nil, errors.New("import sebelumnya gagal; gunakan Idempotency-Key baru setelah memperbaiki data")
			}
			return nil, errors.New("import dengan Idempotency-Key ini masih diproses")
		}
	}

	result := &domain.BulkMenuImportResult{ImportID: record.ID, Preview: preview}
	reader := csv.NewReader(bytes.NewReader(content))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	firstLine := strings.SplitN(string(content), "\n", 2)[0]
	if strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
		reader.Comma = ';'
	}
	records, err := reader.ReadAll()
	if err != nil {
		result.Errors = []domain.CatalogImportRowError{{Row: 1, Message: "CSV tidak valid: " + err.Error()}}
		if !preview {
			_ = governance.CompleteCatalogImport(ctx, record.ID, "rejected", *result)
		}
		return result, nil
	}
	if len(records) < 2 {
		result.Errors = []domain.CatalogImportRowError{{Row: 1, Message: "CSV wajib memiliki header dan minimal satu baris"}}
		if !preview {
			_ = governance.CompleteCatalogImport(ctx, record.ID, "rejected", *result)
		}
		return result, nil
	}
	columns := map[string]int{}
	for index, value := range records[0] {
		columns[normalizeCSVColumn(value)] = index
	}
	nameIndex := firstCSVColumn(columns, "nama", "name", "menu_name")
	priceIndex := firstCSVColumn(columns, "harga", "price", "harga_idr")
	categoryIndex := firstCSVColumn(columns, "kategori", "category", "category_name")
	if nameIndex < 0 || priceIndex < 0 || categoryIndex < 0 {
		result.Errors = []domain.CatalogImportRowError{{Row: 1, Message: "Header wajib: nama, harga, kategori"}}
		if !preview {
			_ = governance.CompleteCatalogImport(ctx, record.ID, "rejected", *result)
		}
		return result, nil
	}
	descriptionIndex := firstCSVColumn(columns, "deskripsi", "description")
	prepIndex := firstCSVColumn(columns, "prep_time_minutes", "prep_time", "waktu_masak")
	imageIndex := firstCSVColumn(columns, "image_url", "foto", "image")
	stockIndex := firstCSVColumn(columns, "stock_quantity", "stock", "stok")
	limitIndex := firstCSVColumn(columns, "daily_sales_limit", "sales_limit", "batas_penjualan_harian")
	statusIndex := firstCSVColumn(columns, "status")

	existingCategories, err := governance.ListCategories(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	categoryBySlug := make(map[string]*domain.MenuCategory, len(existingCategories))
	for _, category := range existingCategories {
		categoryBySlug[category.Slug] = category
	}
	newCategories := make([]*domain.MenuCategory, 0)
	items := make([]*domain.MenuItem, 0, len(records)-1)
	seenNames := map[string]bool{}
	for index, row := range records[1:] {
		line := index + 2
		result.Rows++
		if len(row) == 0 || strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		name := strings.TrimSpace(csvValue(row, nameIndex))
		price, priceErr := strconv.ParseInt(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(csvValue(row, priceIndex)), ".", ""), ",", ""), 10, 64)
		categoryName := strings.TrimSpace(csvValue(row, categoryIndex))
		rowErrors := make([]string, 0)
		if name == "" || len(name) > 150 {
			rowErrors = append(rowErrors, "nama wajib diisi dan maksimal 150 karakter")
		}
		if priceErr != nil || price <= 0 {
			rowErrors = append(rowErrors, "harga harus berupa angka lebih dari 0")
		}
		if categoryName == "" || len(categoryName) > 80 {
			rowErrors = append(rowErrors, "kategori wajib diisi dan maksimal 80 karakter")
		}
		if seenNames[strings.ToLower(name)] {
			rowErrors = append(rowErrors, "nama menu duplikat dalam file")
		}
		prep := 15
		if prepIndex >= 0 && strings.TrimSpace(csvValue(row, prepIndex)) != "" {
			parsed, prepErr := strconv.Atoi(strings.TrimSpace(csvValue(row, prepIndex)))
			if prepErr != nil || parsed < 1 || parsed > 180 {
				rowErrors = append(rowErrors, "prep_time_minutes harus 1-180")
			} else {
				prep = parsed
			}
		}
		status := strings.ToLower(strings.TrimSpace(csvValue(row, statusIndex)))
		if status != "" && !validMenuLifecycleStatus(status) {
			rowErrors = append(rowErrors, "status menu tidak valid")
		}
		var image *string
		if imageIndex >= 0 && strings.TrimSpace(csvValue(row, imageIndex)) != "" {
			value := strings.TrimSpace(csvValue(row, imageIndex))
			if imageErr := validateMenuImageInput(domain.MenuItemImageInput{URL: value}); imageErr != nil {
				rowErrors = append(rowErrors, imageErr.Error())
			} else {
				image = &value
			}
		}
		var stock, dailyLimit *int
		if stockIndex >= 0 && strings.TrimSpace(csvValue(row, stockIndex)) != "" {
			parsed, stockErr := strconv.Atoi(strings.TrimSpace(csvValue(row, stockIndex)))
			if stockErr != nil || parsed < 0 {
				rowErrors = append(rowErrors, "stock_quantity harus angka >= 0")
			} else {
				stock = &parsed
			}
		}
		if limitIndex >= 0 && strings.TrimSpace(csvValue(row, limitIndex)) != "" {
			parsed, limitErr := strconv.Atoi(strings.TrimSpace(csvValue(row, limitIndex)))
			if limitErr != nil || parsed < 0 {
				rowErrors = append(rowErrors, "daily_sales_limit harus angka >= 0")
			} else {
				dailyLimit = &parsed
			}
		}
		if len(rowErrors) > 0 {
			for _, message := range rowErrors {
				result.Errors = append(result.Errors, domain.CatalogImportRowError{Row: line, Message: message})
			}
			continue
		}
		seenNames[strings.ToLower(name)] = true
		slug := slugifyMenuCategory(categoryName)
		category := categoryBySlug[slug]
		if category == nil {
			category = &domain.MenuCategory{ID: uuid.New().String(), MerchantID: m.ID, Name: categoryName, Slug: slug, Status: "active"}
			categoryBySlug[slug] = category
			newCategories = append(newCategories, category)
		}
		if category.Status != "active" {
			result.Errors = append(result.Errors, domain.CatalogImportRowError{Row: line, Message: "kategori sedang diarsipkan"})
			continue
		}
		description := strings.TrimSpace(csvValue(row, descriptionIndex))
		var descriptionPtr *string
		if description != "" {
			descriptionPtr = &description
		}
		item := &domain.MenuItem{ID: uuid.New().String(), MerchantID: m.ID, Nama: name, Deskripsi: descriptionPtr, Harga: price, Kategori: category.Name,
			CategoryID: &category.ID, PrepTimeMinutes: prep, IsAvailable: false, Status: domain.MenuItemStatusModerationPending,
			ModerationStatus: domain.MenuModerationPending, StockQuantity: stock, DailySalesLimit: dailyLimit}
		if image != nil {
			item.Foto = image
			item.Images = []domain.MenuItemImage{{URL: *image, IsPrimary: true}}
		}
		if dailyLimit != nil {
			resetAt := nextInventoryReset(time.Now())
			item.SalesResetAt = &resetAt
		}
		items = append(items, item)
	}
	if result.Rows > 1000 {
		result.Errors = append(result.Errors, domain.CatalogImportRowError{Row: 1, Message: "maksimal 1000 baris per import"})
	}
	currentCount, countErr := s.menuRepo.CountByMerchant(ctx, m.ID)
	if countErr != nil {
		return nil, countErr
	}
	if currentCount+len(items) > 1000 {
		result.Errors = append(result.Errors, domain.CatalogImportRowError{Row: 1, Message: "batas total 1000 item menu merchant terlampaui"})
	}
	if len(result.Errors) > 0 {
		result.Committed = false
		if !preview {
			_ = governance.CompleteCatalogImport(ctx, record.ID, "rejected", *result)
		}
		return result, nil
	}
	result.CreatedCount = len(items)
	if preview {
		return result, nil
	}
	result.Committed = true
	if err := governance.BulkImportMenu(ctx, m.ID, record.ID, items, newCategories, *result); err != nil {
		result.Committed = false
		_ = governance.CompleteCatalogImport(ctx, record.ID, "failed", *result)
		return nil, err
	}
	return result, nil
}

func normalizeCSVColumn(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	return strings.NewReplacer(" ", "_", "-", "_", ".", "_").Replace(value)
}

func firstCSVColumn(columns map[string]int, names ...string) int {
	for _, name := range names {
		if index, ok := columns[name]; ok {
			return index
		}
	}
	return -1
}

func csvValue(row []string, index int) string {
	if index < 0 || index >= len(row) {
		return ""
	}
	return row[index]
}
