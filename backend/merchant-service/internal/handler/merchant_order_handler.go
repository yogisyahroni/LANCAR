package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"tembus/merchant-service/internal/domain"
)

// Order Action (FOOD-BIKE-017/021)
// ─────────────────────────────────────────────

// AcceptOrder godoc
// @Summary Terima order food
// @Tags merchant
// @Param id path string true "Order ID"
// @Success 200 {object} object
// @Router /merchant/orders/{id}/accept [post]
func (h *MerchantHandler) AcceptOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	orderID := r.PathValue("id")
	if err := h.svc.AcceptOrder(r.Context(), userID, orderID); err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// MarkReady godoc
// @Summary Tandai pesanan siap (masak selesai) → mulai cari kurir
// @Description Merchant menekan tombol "Pesanan Siap" (FB-125). Status preparing → searching.
// @Tags merchant
// @Param id path string true "Order ID"
// @Success 200 {object} map[string]bool
// @Router /merchant/orders/{id}/ready [post]
func (h *MerchantHandler) MarkReady(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	orderID := r.PathValue("id")
	if err := h.svc.MarkReady(r.Context(), userID, orderID); err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// GetOrderDetail returns the database-backed detail, courier state, financial
// projection and ordered transition timeline for one merchant-owned order.
func (h *MerchantHandler) GetOrderDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	orderID := strings.TrimSpace(r.PathValue("id"))
	if orderID == "" {
		h.respondError(w, http.StatusBadRequest, "order id wajib diisi")
		return
	}
	detail, err := h.svc.GetOrderDetail(r.Context(), userID, orderID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, detail)
}

// @Summary Update rekening bank merchant
// @Description Update rekening bank untuk payout settlement (FB-114).
// @Tags merchant
// @Accept json
// @Param request body domain.UpdateBankAccountRequest true "rekening baru"
// @Success 200 {object} domain.Merchant
// @Router /merchant/bank-account [put]
func (h *MerchantHandler) UpdateBankAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var body domain.UpdateBankAccountRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if !requireStepUp(r) {
		h.respondError(w, http.StatusUnauthorized, "step-up authentication (TOTP) wajib untuk rekening payout")
		return
	}
	if len(strings.TrimSpace(body.IdempotencyKey)) < 12 {
		h.respondError(w, http.StatusBadRequest, "idempotency_key minimal 12 karakter untuk rekening payout")
		return
	}
	merchant, err := h.svc.UpdateBankAccount(r.Context(), userID, body)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, merchant)
}

// RejectOrder godoc
// @Summary Tolak order food (wajib reason)
// @Tags merchant
// @Accept json
// @Param id path string true "Order ID"
// @Param request body domain.MerchantOrderActionRequest true "reason wajib"
// @Success 200 {object} object
// @Router /merchant/orders/{id}/reject [post]
func (h *MerchantHandler) RejectOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	orderID := r.PathValue("id")
	var body domain.MerchantOrderActionRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if err := h.svc.RejectOrder(r.Context(), userID, orderID, body.Reason, body.RejectReason); err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// CancelOrder cancels a food order after merchant acceptance. The service
// forwards the mutation to order-service's canonical lifecycle boundary so
// refund, courier release, and audit remain server-authoritative.
func (h *MerchantHandler) CancelOrder(w http.ResponseWriter, r *http.Request) {
	// Service ini tidak punya lapisan yang menolak metode salah (rute lewat
	// BaseChainWithAudit, yang memakai r.Method hanya untuk audit), jadi handler
	// harus memeriksanya sendiri. Tanpa ini GET masuk ke badan handler dan
	// dijawab 400 dari dekode body kosong, bukan 405.
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	canceller, ok := h.svc.(domain.MerchantOrderCancellationService)
	if !ok {
		h.respondError(w, http.StatusNotImplemented, "Pembatalan order belum tersedia")
		return
	}
	orderID := strings.TrimSpace(r.PathValue("id"))
	var body domain.MerchantOrderActionRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if strings.TrimSpace(body.Reason) == "" {
		h.respondError(w, http.StatusBadRequest, "Alasan pembatalan wajib diisi")
		return
	}
	if err := canceller.CancelOrder(r.Context(), userID, orderID, body.Reason, strings.TrimSpace(r.Header.Get("Idempotency-Key"))); err != nil {
		h.respondError(w, http.StatusConflict, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// GetStruk godoc
// @Summary Struk pembelian order food
// @Description Ambil data struk pembelian + QR code (berisi handover token) untuk dicetak merchant. Hanya order milik merchant yang approved.
// @Tags merchant
// @Produce json
// @Param id path string true "Order ID"
// @Success 200 {object} domain.StrukData
// @Failure 400 {object} map[string]string
// @Router /merchant/orders/{id}/struk [get]
func (h *MerchantHandler) GetStruk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	orderID := r.PathValue("id")
	if orderID == "" {
		h.respondError(w, http.StatusBadRequest, "order id wajib diisi")
		return
	}
	struk, err := h.svc.GetStruk(r.Context(), userID, orderID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, struk)
}

// ListOrders godoc
// @Summary List order food merchant
// @Tags merchant
// @Produce json
// @Param status query string false "filter status"
// @Param page query int false "page"
// @Param page_size query int false "page_size"
// @Success 200 {object} object
// @Router /merchant/orders [get]
func (h *MerchantHandler) ListOrders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	status := r.URL.Query().Get("status")
	page, pageSize := parsePagination(r)
	orders, total, err := h.svc.ListOrders(r.Context(), userID, status, page, pageSize)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"orders": orders, "total": total, "page": page, "page_size": pageSize,
	})
}

// GetOrderCounts returns canonical tab badge counts for the merchant order board.
func (h *MerchantHandler) GetOrderCounts(w http.ResponseWriter, r *http.Request) {
	// Lihat catatan di CancelOrder: tidak ada middleware yang menegakkan metode.
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	counts, err := h.svc.GetOrderCounts(r.Context(), userID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, counts)
}

// GetPOSIntegrationStatus returns connector health and unresolved delivery
// reconciliation for the authenticated merchant. It is deliberately read
// only: connector status cannot authorize a customer order acceptance.
func (h *MerchantHandler) GetPOSIntegrationStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	if h.integrationRepo == nil {
		h.respondError(w, http.StatusServiceUnavailable, "status integrasi POS belum tersedia")
		return
	}
	status, err := h.integrationRepo.GetPOSStatusByOwnerUser(r.Context(), userID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, status)
}

// GetPOSReconciliation exposes only open provider delivery mismatches for the
// authenticated merchant. It is read-only; retry/resolve remains owned by the
// integration gateway so the portal cannot create a second order receipt.
func (h *MerchantHandler) GetPOSReconciliation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	if h.integrationRepo == nil {
		h.respondError(w, http.StatusServiceUnavailable, "rekonsiliasi integrasi belum tersedia")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.integrationRepo.ListPOSReconciliationByOwnerUser(r.Context(), userID, limit)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, map[string]any{"items": items, "server_authoritative": true})
}

// ─────────────────────────────────────────────
// Report Penjualan (FB-086)
// ─────────────────────────────────────────────

// GetSalesReport godoc
// @Summary Rekap penjualan merchant
// @Description Rekap order + GMV + item terlaris periode daily (hari ini) / weekly (7 hari terakhir).
// @Tags merchant
// @Produce json
// @Param period query string false "daily | weekly (default daily)"
// @Success 200 {object} domain.SalesReportSummary
// @Router /merchant/reports [get]
func (h *MerchantHandler) GetSalesReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	summary, err := h.svc.GetSalesReport(r.Context(), userID, r.URL.Query().Get("period"))
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, summary)
}

// ExportSalesReport godoc
// @Summary Export CSV transaksi penjualan
// @Description Download CSV baris transaksi periode (order delivered).
// @Tags merchant
// @Produce text/csv
// @Param period query string false "daily | weekly (default daily)"
// @Success 200 {string} string "CSV"
// @Router /merchant/reports/export [get]
func (h *MerchantHandler) ExportSalesReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	period := r.URL.Query().Get("period")
	csvData, err := h.svc.ExportSalesReportCSV(r.Context(), userID, period)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=merchant-sales-"+period+".csv")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(csvData))
}

// GetSettlements godoc
// @Summary Riwayat pencairan/payout merchant
// @Description Daftar settlement (status, nominal, referensi) + total cair & ditahan.
// @Tags merchant
// @Produce json
// @Success 200 {object} domain.SettlementSummary
// @Router /merchant/settlements [get]
func (h *MerchantHandler) GetSettlements(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	summary, err := h.svc.ListSettlements(r.Context(), userID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, summary)
}

// GetFinanceStatement godoc
// @Summary Merchant finance statement
// @Description Statement immutable dengan komponen sales, komisi, pajak, promo, refund, Ads, adjustment, fee, dan payout terpisah; termasuk queue discrepancy merchant.
// @Tags merchant
// @Produce json
// @Param limit query int false "Jumlah baris maksimum (default 100, maksimum 500)"
// @Success 200 {object} domain.MerchantFinanceStatement
// @Router /merchant/finance-statement [get]
func (h *MerchantHandler) GetFinanceStatement(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	statement, err := h.svc.GetFinanceStatement(r.Context(), userID, limit)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, statement)
}

// GetCommissionTerms returns the currently applicable food commission policy
// and introductory-program progress for the authenticated merchant.
func (h *MerchantHandler) GetCommissionTerms(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	terms, err := h.svc.GetCommissionTerms(r.Context(), userID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, terms)
}

// ExportFinanceStatementCSV exports the immutable finance projection through
// an audited POST command. The browser never calculates or edits statement
// amounts; it only downloads the server-generated CSV.
func (h *MerchantHandler) ExportFinanceStatementCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	csvData, err := h.svc.ExportFinanceStatementCSV(r.Context(), userID, limit)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=merchant-finance-statement.csv")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(csvData))
}

// GetQualityScore godoc
// @Summary Merchant quality scorecard
// @Description Score operasional berbobot dari acceptance/timeout, prep, availability, review, refund/cancel, dan policy review.
// @Tags merchant
// @Produce json
// @Success 200 {object} domain.MerchantQualityScore
// @Router /merchant/quality-score [get]
func (h *MerchantHandler) GetQualityScore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	score, err := h.svc.GetQualityScore(r.Context(), userID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, score)
}

// SubmitQualityAppeal godoc
// @Summary Ajukan appeal score quality merchant
// @Description Merchant mengajukan review atas scorecard dan metric material tertentu.
// @Tags merchant
// @Accept json
// @Produce json
// @Success 201 {object} domain.MerchantQualityAppeal
// @Router /merchant/quality-score/appeals [post]
func (h *MerchantHandler) SubmitQualityAppeal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var input domain.MerchantQualityAppealRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	appeal, err := h.svc.SubmitQualityAppeal(r.Context(), userID, input)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusCreated, appeal)
}

// GetEnforcementStatus returns current merchant/branch/item/Ads policy
// actions, safe active-order counts and appeal history.
func (h *MerchantHandler) GetEnforcementStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	status, err := h.svc.GetEnforcementStatus(r.Context(), userID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, status)
}

// SubmitEnforcementAppeal records a merchant remediation/appeal request. It
// never mutates the enforcement action from the client side.
func (h *MerchantHandler) SubmitEnforcementAppeal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var input domain.MerchantEnforcementAppealRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	appeal, err := h.svc.SubmitEnforcementAppeal(r.Context(), userID, input)
	if err != nil {
		if strings.Contains(err.Error(), "sudah ditutup") {
			h.respondError(w, http.StatusConflict, err.Error())
			return
		}
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusCreated, appeal)
}

// ReviewQualityAppeal godoc
// @Summary Review admin/support untuk appeal quality merchant
// @Description Keputusan appeal diaudit dengan actor role, review note, dan step-up authentication.
// @Tags merchant admin
// @Accept json
// @Produce json
// @Success 200 {object} domain.MerchantQualityAppeal
// @Router /merchant/quality-score/appeals/{id}/review [post]
func (h *MerchantHandler) ReviewQualityAppeal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	actorID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	role := strings.ToLower(strings.TrimSpace(r.Header.Get("X-User-Role")))
	if !isOperatingStateOverrideRole(role) {
		h.respondError(w, http.StatusForbidden, "role tidak berwenang me-review appeal")
		return
	}
	if !requireStepUp(r) {
		h.respondError(w, http.StatusUnauthorized, "step-up authentication (TOTP) wajib untuk review appeal")
		return
	}
	var input domain.MerchantQualityAppealReviewRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	appeal, err := h.svc.ReviewQualityAppeal(r.Context(), actorID, role, r.PathValue("id"), input)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, appeal)
}

// GetCustomerReviews godoc
// @Summary Review customer merchant
// @Description Ringkasan rating dan review customer dari merchant_ratings.
// @Tags merchant
// @Produce json
// @Param page query int false "Nomor halaman"
// @Param page_size query int false "Jumlah per halaman (maks 100)"
// @Success 200 {object} domain.MerchantReviewsResponse
// @Router /merchant/reviews [get]
func (h *MerchantHandler) GetCustomerReviews(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	page, pageSize := parsePagination(r)
	result, err := h.svc.GetCustomerReviews(r.Context(), userID, page, pageSize)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, result)
}

// ReplyToCustomerReview godoc
// @Summary Balas review customer
// @Description Menyimpan atau memperbarui tanggapan merchant untuk review miliknya.
// @Tags merchant
// @Accept json
// @Produce json
// @Param id path string true "ID review"
// @Param request body domain.CreateMerchantReviewReplyInput true "tanggapan merchant"
// @Success 200 {object} domain.MerchantReviewReply
// @Router /merchant/reviews/{id}/reply [post]
func (h *MerchantHandler) ReplyToCustomerReview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var body domain.CreateMerchantReviewReplyInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	reply, err := h.svc.ReplyToCustomerReview(r.Context(), userID, r.PathValue("id"), body)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, reply)
}

// RequestWithdrawal godoc
// @Summary Ajukan pencairan saldo merchant (M7)
// @Description Merchant ajukan penarikan saldo tersedia ke rekening.
// @Tags merchant
// @Accept json
// @Param request body domain.CreateMerchantWithdrawalInput true "detail penarikan"
// @Success 202 {object} object
// @Router /merchant/withdraw [post]
func (h *MerchantHandler) RequestWithdrawal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	var body domain.CreateMerchantWithdrawalInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if !requireStepUp(r) {
		h.respondError(w, http.StatusUnauthorized, "step-up authentication (TOTP) wajib untuk payout")
		return
	}
	if len(strings.TrimSpace(body.IdempotencyKey)) < 12 || strings.TrimSpace(body.ApprovalID) == "" {
		h.respondError(w, http.StatusBadRequest, "idempotency_key dan approval_id wajib untuk payout")
		return
	}
	rec, available, err := h.svc.RequestWithdrawal(r.Context(), userID, body)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusAccepted, map[string]interface{}{
		"message":       "Permintaan pencairan diterima",
		"withdrawal":    rec,
		"available_idr": available,
	})
}

// ListWithdrawals godoc
// @Summary Riwayat permintaan pencairan merchant (M7)
// @Tags merchant
// @Produce json
// @Success 200 {array} domain.MerchantWithdrawalRecord
// @Router /merchant/withdrawals [get]
func (h *MerchantHandler) ListWithdrawals(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	records, err := h.svc.ListWithdrawals(r.Context(), userID, 50)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, records)
}

// @Description Return items + harga lama order food status pending_merchant milik merchant.
// @Tags merchant
// @Produce json
// @Param id path string true "Order ID"
// @Success 200 {object} domain.OrderEditData
// @Router /merchant/orders/{id}/items [get]
func (h *MerchantHandler) GetOrderEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	orderID := r.PathValue("id")
	if orderID == "" {
		h.respondError(w, http.StatusBadRequest, "order id wajib diisi")
		return
	}
	data, err := h.svc.GetOrderEdit(r.Context(), userID, orderID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, data)
}

// EditOrderItems godoc
// @Summary Edit item order food sebelum konfirmasi
// @Description Merchant ganti/tambah/hapus item saat status pending_merchant. Nilai baru tidak boleh melebihi nilai order awal. Customer di-notif via push.
// @Tags merchant
// @Accept json
// @Produce json
// @Param id path string true "Order ID"
// @Param request body domain.EditOrderItemsRequest true "Items baru"
// @Success 200 {object} domain.EditOrderResult
// @Router /merchant/orders/{id}/items [put]
func (h *MerchantHandler) EditOrderItems(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	orderID := r.PathValue("id")
	if orderID == "" {
		h.respondError(w, http.StatusBadRequest, "order id wajib diisi")
		return
	}
	var req domain.EditOrderItemsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	result, err := h.svc.EditOrderItems(r.Context(), userID, orderID, req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, result)
}

// PartialRejectOrder godoc
// @Summary Refund item food yang tidak tersedia
// @Description Merchant mengembalikan sebagian item tanpa membatalkan seluruh order.
// @Tags merchant
// @Accept json
// @Produce json
// @Param id path string true "Order ID"
// @Param request body domain.PartialRejectOrderRequest true "Item tidak tersedia"
// @Success 200 {object} domain.PartialRejectResult
// @Router /merchant/orders/{id}/items/unavailable [post]
func (h *MerchantHandler) PartialRejectOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	orderID := r.PathValue("id")
	if orderID == "" {
		h.respondError(w, http.StatusBadRequest, "order id wajib diisi")
		return
	}
	var req domain.PartialRejectOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	result, err := h.svc.PartialRejectOrder(r.Context(), userID, orderID, req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, result)
}

// ProposeFoodSubstitution godoc
// @Summary Usulkan item pengganti untuk pesanan food
// @Description Proposal dihitung dan disimpan oleh order-service; customer wajib memberi keputusan.
// @Tags merchant
// @Accept json
// @Produce json
// @Param id path string true "Order ID"
// @Param request body domain.ProposeMerchantSubstitutionRequest true "Item asli dan pengganti"
// @Success 200 {object} domain.MerchantSubstitutionProposal
// @Router /merchant/orders/{id}/substitution [post]
func (h *MerchantHandler) ProposeFoodSubstitution(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := h.parseUserID(w, r)
	if !ok {
		return
	}
	orderID := strings.TrimSpace(r.PathValue("id"))
	if orderID == "" {
		h.respondError(w, http.StatusBadRequest, "order id wajib diisi")
		return
	}
	var req domain.ProposeMerchantSubstitutionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	req.IdempotencyKey = strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = strings.TrimSpace(r.Header.Get("X-Idempotency-Key"))
	}
	if len(req.IdempotencyKey) < 12 || len(req.IdempotencyKey) > 160 {
		h.respondError(w, http.StatusBadRequest, "Idempotency-Key wajib 12-160 karakter")
		return
	}
	proposal, err := h.svc.ProposeFoodSubstitution(r.Context(), userID, orderID, req)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.respondJSON(w, http.StatusOK, proposal)
}

func parsePagination(r *http.Request) (int, int) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 50
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}
