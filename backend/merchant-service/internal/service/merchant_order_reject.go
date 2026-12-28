package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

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
