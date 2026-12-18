package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/handler"
	"tembus/order-service/internal/middleware"
)

// RH-016 butir 3. Antrean tahanan insentif adalah permukaan operator: ia
// menyebut order, pengemudi, dan nominal uang yang ditahan. Gerbangnya diuji di
// sini karena satu kesalahan di lapisan ini membocorkan data keuangan per
// pengemudi ke siapa pun yang punya token sah.
type fakeIncentiveHoldQueue struct {
	holds []domain.RideIncentiveHold
	calls int
	limit int
	err   error
}

func (f *fakeIncentiveHoldQueue) ListPendingIncentiveHolds(_ context.Context, limit int) ([]domain.RideIncentiveHold, error) {
	f.calls++
	f.limit = limit
	if f.err != nil {
		return nil, f.err
	}
	return f.holds, nil
}

func incentiveHoldRequest(role, userID string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ride/incentive-holds/pending", nil)
	ctx := req.Context()
	if userID != "" {
		ctx = context.WithValue(ctx, middleware.UserIDKey, userID)
	}
	if role != "" {
		ctx = context.WithValue(ctx, middleware.RoleKey, role)
	}
	return req.WithContext(ctx)
}

func TestIncentiveHoldQueueRequiresStaffRole(t *testing.T) {
	queue := &fakeIncentiveHoldQueue{holds: []domain.RideIncentiveHold{{
		OrderID: uuid.New(), DriverID: uuid.New(), HeldIDR: 1500, OfferedAt: time.Now().UTC(),
	}}}
	h := handler.NewRideIncentiveHoldHandler(queue)

	// Peran non-staf ditolak, dan pembacaan tidak boleh terjadi sama sekali:
	// menolak setelah membaca tetap meninggalkan jejak akses ke data keuangan.
	for _, role := range []string{"customer", "courier", "merchant"} {
		rec := httptest.NewRecorder()
		h.Pending(rec, incentiveHoldRequest(role, uuid.New().String()))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("peran %q: status = %d, want 403", role, rec.Code)
		}
	}
	if queue.calls != 0 {
		t.Fatalf("antrean dibaca %d kali untuk peran non-staf", queue.calls)
	}
}

// Tanpa identitas sama sekali, jawabannya 401 — bukan 403. Bedanya penting:
// 403 memberi tahu pemanggil anonim bahwa endpoint ini ada dan apa isinya.
func TestIncentiveHoldQueueRequiresIdentity(t *testing.T) {
	queue := &fakeIncentiveHoldQueue{}
	h := handler.NewRideIncentiveHoldHandler(queue)

	rec := httptest.NewRecorder()
	h.Pending(rec, incentiveHoldRequest("", ""))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if queue.calls != 0 {
		t.Fatalf("antrean dibaca tanpa identitas")
	}
}

// Handler yang terdaftar tanpa reader adalah kesalahan wiring. Jawabannya 503,
// bukan panic: satu setter yang lupa dipanggil tidak boleh menjatuhkan proses.
func TestIncentiveHoldQueueWithoutReaderIsUnavailable(t *testing.T) {
	h := handler.NewRideIncentiveHoldHandler(nil)

	rec := httptest.NewRecorder()
	h.Pending(rec, incentiveHoldRequest("admin", uuid.New().String()))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestIncentiveHoldQueueServesStaff(t *testing.T) {
	orderID, driverID := uuid.New(), uuid.New()
	offeredAt := time.Now().UTC().Add(-3 * time.Hour).Truncate(time.Second)
	queue := &fakeIncentiveHoldQueue{holds: []domain.RideIncentiveHold{{
		OrderID:            orderID,
		DriverID:           driverID,
		CourierName:        "Kurir Uji",
		HeldIDR:            1500,
		FareIDR:            30000,
		DriverNetPayoutIDR: 24000,
		OfferedAt:          offeredAt,
		WaitingHours:       3,
	}}}
	h := handler.NewRideIncentiveHoldHandler(queue)

	rec := httptest.NewRecorder()
	h.Pending(rec, incentiveHoldRequest("admin", uuid.New().String()))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Data struct {
			Holds []map[string]any `json:"holds"`
			Count int              `json:"count"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("respons bukan JSON yang terbaca: %v (%s)", err, rec.Body.String())
	}
	if body.Data.Count != 1 || len(body.Data.Holds) != 1 {
		t.Fatalf("count = %d, holds = %d, want 1/1", body.Data.Count, len(body.Data.Holds))
	}
	hold := body.Data.Holds[0]
	if hold["order_id"] != orderID.String() {
		t.Fatalf("order_id = %v, want %s", hold["order_id"], orderID)
	}
	// Nominal uang harus sampai ke konsol apa adanya: peninjau memutuskan
	// berdasarkan angka ini, bukan berdasarkan ringkasan.
	if hold["held_idr"].(float64) != 1500 {
		t.Fatalf("held_idr = %v, want 1500", hold["held_idr"])
	}
}
