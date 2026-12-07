package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"tembus/merchant-service/internal/domain"
)

func (s *merchantServiceImpl) AcceptOrder(ctx context.Context, userID string, orderID string) error {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return err
	}
	if transitionRepo, ok := s.orderRepo.(domain.MerchantOrderTransitionRepository); ok {
		err = transitionRepo.TransitionOrder(ctx, m.ID, orderID, "preparing", userID, "Merchant menerima pesanan", "", "merchant-order:accept:"+orderID)
	} else {
		err = s.orderRepo.AcceptOrder(ctx, m.ID, orderID)
	}
	if err != nil {
		return err
	}
	// FB-124: customer harus dapat notifikasi inbox saat merchant menerima order.
	// Non-blocking: accept tetap sukses walau delivery notif gagal.
	go s.notifyCustomerAccepted(orderID)
	return nil
}

// RejectOrder: merchant menolak order food. Status → cancelled + reason.
// FB-081: setelah tolak sukses → catat order_event + trigger refund 100%
// otomatis (pending_merchant = free window). Refund fire-and-forget ke
// order-service — kegagalan HTTP tidak menggagalkan reject (bisa di-trigger
// ulang manual oleh admin via /internal/refunds/process).
func (s *merchantServiceImpl) RejectOrder(ctx context.Context, userID string, orderID string, reason string, rejectReason string) error {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return err
	}
	// FB-122: reject_reason enum terstruktur. Label otomatis dari enum —
	// kalau merchant tidak kirim enum, fallback ke "lainnya".
	label := reason
	if code, ok := normalizeRejectReason(rejectReason); ok {
		rejectReason = code
		label = rejectReasonLabel(code)
		if strings.TrimSpace(reason) != "" && reason != label {
			label = label + " (" + reason + ")"
		}
	}
	if strings.TrimSpace(label) == "" {
		return errors.New("reason wajib diisi saat menolak order")
	}
	// Rejection uses the same order-service boundary as post-accept merchant
	// cancellation. This keeps the state transition, audit, inventory release,
	// refund policy, and merchant cancellation fee in one transaction instead
	// of splitting them across a direct merchant DB update plus an async refund.
	return s.cancelFoodOrderThroughOrderService(ctx, m.ID, userID, orderID, label, rejectReason, "merchant-order:reject:"+orderID, "merchant")
}

// CancelOrder cancels an accepted food order through order-service's
// canonical transition boundary. This is intentionally not a direct UPDATE
// in merchant-service: cancellation must atomically release any active
// courier assignment, calculate the refund policy from the previous status,
// and write the lifecycle audit event.
func (s *merchantServiceImpl) CancelOrder(ctx context.Context, userID, orderID, reason, idempotencyKey string) error {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return errors.New("alasan pembatalan wajib diisi")
	}
	if len(reason) > 500 {
		return errors.New("alasan pembatalan terlalu panjang")
	}

	return s.cancelFoodOrderThroughOrderService(ctx, m.ID, userID, orderID, reason, "", idempotencyKey, "merchant")
}

// cancelFoodOrderThroughOrderService is the merchant-service client for the
// canonical food cancellation boundary. The order-service transaction owns
// lifecycle validation and all financial side effects; merchant-service only
// supplies the authenticated merchant context and structured reason.
func (s *merchantServiceImpl) cancelFoodOrderThroughOrderService(ctx context.Context, merchantID, actorID, orderID, reason, rejectReason, idempotencyKey, chargeCancellationFeeTo string) error {
	orderServiceURL := strings.TrimSpace(os.Getenv("ORDER_SERVICE_URL"))
	if orderServiceURL == "" || strings.Contains(orderServiceURL, "localhost") || strings.Contains(orderServiceURL, "127.0.0.1") {
		orderServiceURL = "http://order-service:8083"
	}
	payload, _ := json.Marshal(map[string]string{
		"order_id":                   orderID,
		"merchant_id":                merchantID,
		"actor_id":                   actorID,
		"reason":                     reason,
		"reject_reason":              rejectReason,
		"charge_cancellation_fee_to": chargeCancellationFeeTo,
	})
	callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost,
		orderServiceURL+"/api/v1/internal/orders/merchant-cancel", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("buat permintaan pembatalan: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Api-Key", os.Getenv("INTERNAL_API_KEY"))
	if strings.TrimSpace(idempotencyKey) != "" {
		req.Header.Set("Idempotency-Key", strings.TrimSpace(idempotencyKey))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("order-service tidak dapat dihubungi: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		log.Printf("[MerchantService] canonical food cancellation rejected order=%s status=%d body=%s", orderID, resp.StatusCode, strings.TrimSpace(string(body)))
		switch resp.StatusCode {
		case http.StatusNotFound:
			return errors.New("pesanan tidak ditemukan")
		case http.StatusForbidden:
			return errors.New("pesanan bukan milik toko ini")
		case http.StatusConflict:
			return errors.New("pesanan sudah berubah atau tidak dapat dibatalkan pada tahap ini")
		default:
			return errors.New("pesanan belum dapat dibatalkan. Coba lagi")
		}
	}
	return nil
}

// MarkReady: merchant menandai order sudah siap (masak selesai) → status
// preparing → searching (mulai cari kurir). FB-125: explicit "Pesanan Siap"
// button (DoorDash-style Order Ready signal) sesuai best practice industri.
// Order harus milik merchant & status preparing. Setelah DB update, proxy ke
// order-service internal matching agar worker segera assign kurir.
func (s *merchantServiceImpl) MarkReady(ctx context.Context, userID string, orderID string) error {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return err
	}
	if transitionRepo, ok := s.orderRepo.(domain.MerchantOrderTransitionRepository); ok {
		if err := transitionRepo.TransitionOrder(ctx, m.ID, orderID, "searching", userID, "Pesanan siap, mencari kurir", "", "merchant-order:ready:"+orderID); err != nil {
			return err
		}
	} else if err := s.orderRepo.MarkReady(ctx, m.ID, orderID); err != nil {
		return err
	}
	// Jejak order event untuk customer/tracking
	if evErr := s.orderRepo.RecordOrderEvent(ctx, orderID, "food_ready", "Pesanan sudah siap, mencari kurir"); evErr != nil {
		log.Printf("[MerchantService] MarkReady: gagal catat order_events utk %s: %v", orderID, evErr)
	}
	// Proxy ke order-service agar worker segera mulai matching kurir (non-blocking).
	go s.triggerOrderMatching(orderID)
	return nil
}

// triggerOrderMatching: POST ke order-service internal matching endpoint agar
// status searching segera diproses worker (cari kurir). Fire-and-forget.
func (s *merchantServiceImpl) triggerOrderMatching(orderID string) {
	orderServiceURL := strings.TrimSpace(os.Getenv("ORDER_SERVICE_URL"))
	if orderServiceURL == "" || strings.Contains(orderServiceURL, "localhost") || strings.Contains(orderServiceURL, "127.0.0.1") {
		orderServiceURL = "http://order-service:8083"
	}
	url := orderServiceURL + "/api/v1/internal/orders/matching?id=" + orderID
	resp, err := http.Post(url, "application/json", nil)
	if err != nil {
		log.Printf("[MerchantService] triggerOrderMatching: gagal POST %s: %v", url, err)
		return
	}
	defer resp.Body.Close()
}

// rejectReasonEnum — kode enum alasan reject merchant (FB-122).
var rejectReasonEnum = map[string]string{
	"stok_habis":     "Stok menu habis",
	"terlalu_sibuk":  "Merchant terlalu sibuk",
	"tutup_mendadak": "Tutup mendadak",
	"lainnya":        "Lainnya",
}

// normalizeRejectReason — validasi & normalisasi kode enum reject.
// Return (kode ternormalisasi, true) kalau valid.
func normalizeRejectReason(code string) (string, bool) {
	c := strings.TrimSpace(strings.ToLower(code))
	if _, ok := rejectReasonEnum[c]; ok {
		return c, true
	}
	return "", false
}

// rejectReasonLabel — label bahasa Indonesia untuk kode enum reject.
func rejectReasonLabel(code string) string {
	if l, ok := rejectReasonEnum[code]; ok {
		return l
	}
	return "Lainnya"
}

// triggerRefundOnMerchantReject — FB-081: panggil order-service
// /api/v1/internal/refunds/process dengan original_status=pending_merchant
// (free window → refund 100%). Pola sama dgn cancel customer di admin-service.
func (s *merchantServiceImpl) triggerRefundOnMerchantReject(orderID, reason string) {
	orderServiceURL := strings.TrimSpace(os.Getenv("ORDER_SERVICE_URL"))
	if orderServiceURL == "" || strings.Contains(orderServiceURL, "localhost") || strings.Contains(orderServiceURL, "127.0.0.1") {
		orderServiceURL = "http://order-service:8083"
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"order_id":                   orderID,
		"reason":                     "Pesanan ditolak merchant: " + reason,
		"original_status":            "pending_merchant",
		"charge_cancellation_fee_to": "merchant", // FB-082: fee jadi piutang merchant
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		orderServiceURL+"/api/v1/internal/refunds/process", bytes.NewReader(payload))
	if err != nil {
		log.Printf("[MerchantService] RejectOrder: gagal buat request refund %s: %v", orderID, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Api-Key", os.Getenv("INTERNAL_API_KEY"))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("[MerchantService] RejectOrder: gagal reach order-service utk refund %s: %v", orderID, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		log.Printf("[MerchantService] RejectOrder: refund %s gagal (status %d): %s", orderID, resp.StatusCode, string(body))
	}
}

// notifyCustomerAccepted — FB-124: kirim notifikasi customer saat merchant
// menerima order. Panggil order-service internal notifications endpoint.
// Fire-and-forget, non-blocking; kegagalan hanya di-log, tidak menggagalkan flow.
func (s *merchantServiceImpl) notifyCustomerAccepted(orderID string) {
	orderServiceURL := strings.TrimSpace(os.Getenv("ORDER_SERVICE_URL"))
	if orderServiceURL == "" || strings.Contains(orderServiceURL, "localhost") || strings.Contains(orderServiceURL, "127.0.0.1") {
		orderServiceURL = "http://order-service:8083"
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"order_id": orderID,
		"title":    "Merchant menerima pesananmu",
		"message":  "Merchant menerima pesananmu — makanan sedang disiapkan",
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		orderServiceURL+"/api/v1/internal/notifications/merchant-accepted", bytes.NewReader(payload))
	if err != nil {
		log.Printf("[MerchantService] AcceptOrder: gagal buat request notif %s: %v", orderID, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Api-Key", os.Getenv("INTERNAL_API_KEY"))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("[MerchantService] AcceptOrder: gagal reach order-service utk notif %s: %v", orderID, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		log.Printf("[MerchantService] AcceptOrder: notif %s gagal (status %d): %s", orderID, resp.StatusCode, string(body))
	}
}

// notifyCustomerRejected — FB-084: kirim push notification ke customer bahwa
// pesanannya ditolak merchant. Panggil order-service
// /api/v1/internal/push/order-cancelled (fire-and-forget, non-blocking —
// dipanggil dari goroutine; kegagalan hanya di-log, tidak menggagalkan flow).
func (s *merchantServiceImpl) notifyCustomerRejected(orderID, reason string) {
	orderServiceURL := strings.TrimSpace(os.Getenv("ORDER_SERVICE_URL"))
	if orderServiceURL == "" || strings.Contains(orderServiceURL, "localhost") || strings.Contains(orderServiceURL, "127.0.0.1") {
		orderServiceURL = "http://order-service:8083"
	}
	message := "Pesanan dibatalkan oleh merchant"
	if reason != "" {
		message = "Pesanan dibatalkan merchant: " + reason
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"order_id": orderID,
		"message":  message,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		orderServiceURL+"/api/v1/internal/push/order-cancelled", bytes.NewReader(payload))
	if err != nil {
		log.Printf("[MerchantService] RejectOrder: gagal buat request push %s: %v", orderID, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Api-Key", os.Getenv("INTERNAL_API_KEY"))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("[MerchantService] RejectOrder: gagal reach order-service utk push %s: %v", orderID, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		log.Printf("[MerchantService] RejectOrder: push %s gagal (status %d): %s", orderID, resp.StatusCode, string(body))
	}
}

func (s *merchantServiceImpl) ListOrders(ctx context.Context, userID string, status string, page, pageSize int) ([]*domain.MerchantOrderView, int, error) {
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

	// Validasi status filter — hanya status yang sah
	allowed := map[string]bool{
		"": true, "pending_merchant": true, "preparing": true, "searching": true,
		"accepted": true, "picking_up": true, "picked_up": true, "delivering": true,
		"delivered": true, "cancelled_by_merchant": true, "cancelled": true,
	}
	if !allowed[status] {
		return nil, 0, fmt.Errorf("status filter tidak dikenal: %s", status)
	}

	rows, err := s.orderRepo.ListByMerchant(ctx, m.ID, status, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.orderRepo.CountByMerchant(ctx, m.ID, status)
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (s *merchantServiceImpl) GetOrderCounts(ctx context.Context, userID string) (*domain.MerchantOrderCounts, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.orderRepo.CountOperationalByMerchant(ctx, m.ID)
}

func (s *merchantServiceImpl) GetOrderDetail(ctx context.Context, userID, orderID string) (*domain.MerchantOrderDetail, error) {
	m, err := s.requireMerchant(ctx, userID)
	if err != nil {
		return nil, err
	}
	repo, ok := s.orderRepo.(domain.MerchantOrderDetailRepository)
	if !ok {
		return nil, errors.New("detail order belum tersedia")
	}
	return repo.GetOrderDetail(ctx, m.ID, strings.TrimSpace(orderID))
}
