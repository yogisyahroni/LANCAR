package handler

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

const efakturExportDir = "./exports"

// efakturPeriodPattern keeps the period out of the generated file name: it is
// concatenated into a path, so anything else is a traversal vector.
var efakturPeriodPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// resolveExportPath confines a requested download to the export directory.
func resolveExportPath(requested string) (string, bool) {
	absExportDir, err := filepath.Abs(efakturExportDir)
	if err != nil {
		return "", false
	}
	absPath, err := filepath.Abs(requested)
	if err != nil || !strings.HasPrefix(absPath, absExportDir+string(os.PathSeparator)) {
		return "", false
	}
	return absPath, true
}

type TaxHandler struct {
	taxService domain.TaxService
}

func NewTaxHandler(ts domain.TaxService) *TaxHandler {
	return &TaxHandler{
		taxService: ts,
	}
}

// GenerateEFakturExport handles the request to generate eFaktur CSV for a given period.
// Expected Query Param: month (YYYY-MM)
func (h *TaxHandler) GenerateEFakturExport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	month := r.URL.Query().Get("month")
	if month == "" {
		http.Error(w, `{"error": "month parameter is required (format: YYYY-MM)"}`, http.StatusBadRequest)
		return
	}
	if !efakturPeriodPattern.MatchString(month) {
		http.Error(w, `{"error": "month must be in YYYY-MM format"}`, http.StatusBadRequest)
		return
	}

	// Fetch user ID from context if using AuthMiddleware
	requestedBy := "system"
	userID := middleware.GetUserIDFromContext(ctx)
	if userID != "" {
		requestedBy = userID
	}

	export, err := h.taxService.GenerateEFakturExport(ctx, month, requestedBy)
	if err != nil {
		middleware.WriteInternalError(w, err, "ERR_TAX", middleware.GetCorrelationID(r.Context()))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(export)
}

// DownloadEFaktur serves the generated CSV file.
// Expected Query Param: file (path inside the export directory)
func (h *TaxHandler) DownloadEFaktur(w http.ResponseWriter, r *http.Request) {
	filePath := r.URL.Query().Get("file")
	if filePath == "" {
		http.Error(w, "file parameter is required", http.StatusBadRequest)
		return
	}

	// Only files inside the export directory are servable; the requested value
	// reaches the filesystem, so it must not be able to climb out of it.
	safePath, ok := resolveExportPath(filePath)
	if !ok {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}

	// Set headers for download
	w.Header().Set("Content-Disposition", "attachment; filename=efaktur.csv")
	w.Header().Set("Content-Type", "text/csv")
	http.ServeFile(w, r, safePath)
}

// UpdateEFakturStatus updates the status of an eFaktur export
func (h *TaxHandler) UpdateEFakturStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	exportID := r.URL.Query().Get("id")
	if exportID == "" {
		http.Error(w, `{"error": "id parameter is required"}`, http.StatusBadRequest)
		return
	}

	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error": "invalid request body"}`, http.StatusBadRequest)
		return
	}

	if err := h.taxService.UpdateEFakturStatus(ctx, exportID, req.Status); err != nil {
		middleware.WriteInternalError(w, err, "ERR_TAX", middleware.GetCorrelationID(r.Context()))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"message": "status updated successfully"}`))
}
