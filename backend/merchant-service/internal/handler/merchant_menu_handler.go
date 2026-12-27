package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"tembus/merchant-service/internal/domain"
	"tembus/merchant-service/internal/service"
)

// ─────────────────────────────────────────────
// UploadMenuItemPhoto — FB-110: upload foto menu dari galeri (bukan cuma URL).
// @Summary Upload menu item photo
// @Description Multipart field "file" (JPG/PNG/WebP, maks 2MB) → return URL publik.
// @Tags merchant menu
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "Foto menu"
// @Success 201 {object} map[string]string
// @Router /api/v1/merchant/menu/upload [post]
func (h *MerchantHandler) UploadMenuItemPhoto(w http.ResponseWriter, r *http.Request) {
	h.handlePhotoUpload(w, r)
}

// UploadMerchantDoc — FB-045: upload dokumen registrasi (KTP/foto toko/rekening).
// @Summary Upload merchant document photo
// @Description Endpoint generic: multipart field "file" (gambar ≤2MB) → URL publik.
// Dipakai untuk KTP pemilik, foto tempat usaha, rekening bank, dsb.
// @Tags merchant
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "Foto dokumen"
// @Success 201 {object} map[string]string
// @Router /api/v1/merchant/upload [post]
func (h *MerchantHandler) UploadMerchantDoc(w http.ResponseWriter, r *http.Request) {
	h.handlePhotoUpload(w, r)
}

// handlePhotoUpload — implementasi upload gambar → URL publik (validasi 2MB + magic bytes).
func (h *MerchantHandler) handlePhotoUpload(w http.ResponseWriter, r *http.Request) {
	if h.uploadSvc == nil {
		h.respondError(w, http.StatusServiceUnavailable, "Upload tidak tersedia")
		return
	}
	if _, ok := h.parseUserID(w, r); !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 2*1024*1024+4096)
	if err := r.ParseMultipartForm(2 * 1024 * 1024); err != nil {
		h.respondError(w, http.StatusRequestEntityTooLarge, "File terlalu besar (maks 2MB)")
		return
	}
	// Berkas temp unggahan dibersihkan setelah respons. Galatnya tidak bisa
	// diperbaiki di sini, tetapi dibuang eksplisit supaya kebocoran berkas
	// temp terlihat saat penyelidikan, bukan hilang tanpa jejak.
	defer func() { _ = r.MultipartForm.RemoveAll() }()

	file, header, err := r.FormFile("file")
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "Field 'file' wajib diisi")
		return
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "Gagal membaca file")
		return
	}

	url, err := h.uploadSvc.Save(r.Context(), header.Filename, content)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, service.ErrMenuPhotoTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		h.respondError(w, status, err.Error())
		return
	}

	h.respondJSON(w, http.StatusCreated, map[string]string{"url": url})
}

// Menu CRUD (FOOD-BIKE-018)
// ─────────────────────────────────────────────

// CreateMenuItem godoc
// @Summary Tambah menu item
// @Tags merchant
// @Accept json
// @Produce json
// @Param request body domain.CreateMenuItemRequest true "Menu Item"
// @Success 201 {object} domain.MenuItem
// @Router /merchant/menu [post]
func (h *MerchantHandler) CreateMenuItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var req domain.CreateMenuItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	item, err := h.svc.CreateMenuItem(r.Context(), userID, req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusCreated, item)
}

// ListMenuItems godoc
// @Summary List menu item merchant
// @Tags merchant
// @Produce json
// @Param page query int false "page"
// @Param page_size query int false "page_size"
// @Success 200 {object} object
// @Router /merchant/menu [get]
func (h *MerchantHandler) ListMenuItems(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	page, pageSize := parsePagination(r)
	items, total, err := h.svc.ListMenuItems(r.Context(), userID, page, pageSize)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"items": items, "total": total, "page": page, "page_size": pageSize,
	})
}

// UpdateMenuItem godoc
// @Summary Update menu item
// @Tags merchant
// @Accept json
// @Produce json
// @Param id path string true "Menu item ID"
// @Param request body domain.UpdateMenuItemRequest true "Update"
// @Success 200 {object} domain.MenuItem
// @Router /merchant/menu/{id} [patch]
func (h *MerchantHandler) UpdateMenuItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	itemID := r.PathValue("id")
	if itemID == "" {
		h.respondError(w, http.StatusBadRequest, "id wajib diisi")
		return
	}
	var req domain.UpdateMenuItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	item, err := h.svc.UpdateMenuItem(r.Context(), userID, itemID, req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, item)
}

// DeleteMenuItem godoc
// @Summary Hapus menu item
// @Tags merchant
// @Param id path string true "Menu item ID"
// @Success 200 {object} object
// @Router /merchant/menu/{id} [delete]
func (h *MerchantHandler) DeleteMenuItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	itemID := r.PathValue("id")
	if err := h.svc.DeleteMenuItem(r.Context(), userID, itemID); err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// SetMenuItemAvailability godoc
// @Summary Toggle ketersediaan menu
// @Tags merchant
// @Accept json
// @Produce json
// @Param id path string true "Menu item ID"
// @Param request body object true "{\"is_available\": false}"
// @Success 200 {object} domain.MenuItem
// @Router /merchant/menu/{id}/availability [patch]
func (h *MerchantHandler) SetMenuItemAvailability(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	itemID := r.PathValue("id")
	var body struct {
		IsAvailable bool `json:"is_available"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	item, err := h.svc.SetMenuItemAvailability(r.Context(), userID, itemID, body.IsAvailable)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, item)
}

// UpdateMenuInventory replaces stock quantity and daily sales limit for one
// merchant-owned menu item. Null values disable the corresponding guard.
func (h *MerchantHandler) UpdateMenuInventory(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	itemID := r.PathValue("id")
	if itemID == "" {
		h.respondError(w, http.StatusBadRequest, "id wajib diisi")
		return
	}
	var req domain.UpdateMenuInventoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	item, err := h.svc.UpdateMenuInventory(r.Context(), userID, itemID, req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, item)
}

// GetMenuItemVariants godoc
// @Summary Ambil varian menu item
// @Description FB-108: grup varian + opsi (Ukuran, Level Pedas, Tambahan...).
// @Tags merchant
// @Param id path string true "Menu item ID"
// @Success 200 {array} domain.MenuItemVariant
// @Router /merchant/menu/{id}/variants [get]
func (h *MerchantHandler) GetMenuItemVariants(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	itemID := r.PathValue("id")
	variants, err := h.svc.GetMenuItemVariants(r.Context(), userID, itemID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, variants)
}

// ReplaceMenuItemVariants godoc
// @Summary Replace semua varian menu item
// @Description FB-108: replace atomik (hapus lama + insert baru). Array
// kosong = hapus semua varian (kembali single-variant).
// @Tags merchant
// @Param id path string true "Menu item ID"
// @Param request body domain.ReplaceMenuItemVariantsRequest true "Varian"
// @Success 200 {array} domain.MenuItemVariant
// @Router /merchant/menu/{id}/variants [put]
func (h *MerchantHandler) ReplaceMenuItemVariants(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	itemID := r.PathValue("id")
	var req domain.ReplaceMenuItemVariantsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	variants, err := h.svc.ReplaceMenuItemVariants(r.Context(), userID, itemID, req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, variants)
}

func (h *MerchantHandler) CreateMenuCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var req domain.CreateMenuCategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	category, err := h.svc.CreateMenuCategory(r.Context(), userID, req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusCreated, category)
}

func (h *MerchantHandler) ListMenuCategories(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	categories, err := h.svc.ListMenuCategories(r.Context(), userID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, categories)
}

// ListMenuItemOutletOverrides returns canonical and effective values for the
// selected outlet. Rows without an override have an empty id and explicitly
// indicate inheritance through null override fields.
func (h *MerchantHandler) ListMenuItemOutletOverrides(w http.ResponseWriter, r *http.Request) {
	if h.outletOverrideSvc == nil {
		h.respondError(w, http.StatusNotImplemented, "fitur pengaturan harga per outlet belum tersedia")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	items, err := h.outletOverrideSvc.ListMenuItemOutletOverrides(
		r.Context(), userID,
		strings.TrimSpace(r.URL.Query().Get("menu_item_id")),
		strings.TrimSpace(r.URL.Query().Get("branch_id")),
	)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, map[string]any{"items": items})
}

// UpsertMenuItemOutletOverride updates only the selected outlet policy. A
// null price/availability/promo clears that override and restores inheritance.
func (h *MerchantHandler) UpsertMenuItemOutletOverride(w http.ResponseWriter, r *http.Request) {
	if h.outletOverrideSvc == nil {
		h.respondError(w, http.StatusNotImplemented, "fitur pengaturan harga per outlet belum tersedia")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPut {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req domain.UpsertMenuItemOutletOverrideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey == "" {
		idempotencyKey = strings.TrimSpace(r.Header.Get("X-Idempotency-Key"))
	}
	result, replay, err := h.outletOverrideSvc.UpsertMenuItemOutletOverride(r.Context(), userID, req, idempotencyKey)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "berubah") {
			status = http.StatusConflict
		}
		h.respondError(w, status, err.Error())
		return
	}
	if replay {
		w.Header().Set("Idempotent-Replay", "true")
	}
	h.respondJSON(w, http.StatusOK, result)
}

func (h *MerchantHandler) UpdateMenuCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	categoryID := r.PathValue("id")
	var req domain.UpdateMenuCategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	category, err := h.svc.UpdateMenuCategory(r.Context(), userID, categoryID, req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, category)
}

func (h *MerchantHandler) ModerateMenuItem(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	role := strings.ToLower(strings.TrimSpace(r.Header.Get("X-User-Role")))
	if role != "super_admin" && role != "ops_admin" && role != "ops_security" && role != "admin" {
		h.respondError(w, http.StatusForbidden, "role tidak berwenang memoderasi menu")
		return
	}
	if !requireStepUp(r) {
		h.respondError(w, http.StatusUnauthorized, "step-up authentication (TOTP) wajib untuk moderasi menu")
		return
	}
	var req domain.ModerateMenuItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	item, err := h.svc.ModerateMenuItem(r.Context(), actorID, role, r.PathValue("id"), req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, item)
}

func (h *MerchantHandler) ImportMenuCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey == "" {
		idempotencyKey = strings.TrimSpace(r.Header.Get("X-Idempotency-Key"))
	}
	var content []byte
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, 5*1024*1024+4096)
		if err := r.ParseMultipartForm(5 * 1024 * 1024); err != nil {
			h.respondError(w, http.StatusRequestEntityTooLarge, "File terlalu besar (maks 5MB)")
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			h.respondError(w, http.StatusBadRequest, "Field 'file' wajib diisi")
			return
		}
		defer file.Close()
		content, err = io.ReadAll(file)
		if err != nil {
			h.respondError(w, http.StatusBadRequest, "Gagal membaca file CSV")
			return
		}
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, 5*1024*1024+1)
		var err error
		content, err = io.ReadAll(r.Body)
		if err != nil {
			h.respondError(w, http.StatusRequestEntityTooLarge, "File terlalu besar (maks 5MB)")
			return
		}
	}
	var result *domain.BulkMenuImportResult
	var err error
	preview := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("preview")), "true") || r.URL.Query().Get("preview") == "1"
	if preview {
		previewSvc, ok := h.svc.(domain.MerchantCatalogPreviewService)
		if !ok {
			h.respondError(w, http.StatusNotImplemented, "validasi preview CSV belum tersedia")
			return
		}
		result, err = previewSvc.PreviewMenuCSV(r.Context(), userID, idempotencyKey, content)
	} else {
		result, err = h.svc.ImportMenuCSV(r.Context(), userID, idempotencyKey, content)
	}
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(result.Errors) > 0 {
		h.respondJSON(w, http.StatusUnprocessableEntity, result)
		return
	}
	if preview {
		h.respondJSON(w, http.StatusOK, result)
		return
	}
	h.respondJSON(w, http.StatusCreated, result)
}

func (h *MerchantHandler) GetCatalogReadiness(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	readiness, err := h.svc.GetCatalogReadiness(r.Context(), userID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, readiness)
}

func (h *MerchantHandler) ListCatalogPublications(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	publications, err := h.svc.ListCatalogPublications(r.Context(), userID, limit)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, map[string]any{"items": publications})
}

func (h *MerchantHandler) PublishCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var body struct {
		ExpectedCatalogVersion *int64 `json:"expected_catalog_version,omitempty"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
			return
		}
	}
	publication, err := h.svc.PublishCatalog(r.Context(), userID, strings.TrimSpace(r.Header.Get("Idempotency-Key")), body.ExpectedCatalogVersion)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "katalog berubah") {
			status = http.StatusConflict
		} else if strings.Contains(err.Error(), "belum siap") {
			status = http.StatusUnprocessableEntity
		}
		h.respondError(w, status, err.Error())
		return
	}
	h.respondJSON(w, http.StatusCreated, publication)
}

func (h *MerchantHandler) RollbackCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var body struct {
		PublicationVersion int64 `json:"publication_version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	publication, err := h.svc.RollbackCatalog(r.Context(), userID, strings.TrimSpace(r.Header.Get("Idempotency-Key")), body.PublicationVersion)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusCreated, publication)
}

// ─────────────────────────────────────────────
