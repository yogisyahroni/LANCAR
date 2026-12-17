package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/middleware"
)

// L11 / Pasal 4(2) huruf j: pengemudi berhak membaca penjelasan sistem otomatis
// yang berdampak pada layanannya. Endpoint ini adalah permukaan untuk itu.
//
// Yang dijaga test ini bukan format JSON-nya, melainkan tiga hal yang mudah
// rusak tanpa disadari: endpoint tidak boleh terbuka tanpa login, tidak boleh
// menerima metode selain GET, dan isinya harus SELURUH katalog — bukan sebagian
// yang kebetulan lolos.

func disclosureRequest(method, userID string) *http.Request {
	req := httptest.NewRequest(method, "/api/v1/ride/driver/algorithm-explanations", nil)
	if userID != "" {
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
	}
	return req
}

// Tanpa identitas -> 401, bukan katalog.
func TestRideDisclosureRequiresAuthentication(t *testing.T) {
	h := NewRideDisclosureHandler()
	recorder := httptest.NewRecorder()

	h.ListExplanations(recorder, disclosureRequest(http.MethodGet, ""))

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; katalog aturan penegakan tidak boleh "+
			"terbuka untuk pemanggil tanpa identitas", recorder.Code)
	}
}

// Metode selain GET -> 405.
func TestRideDisclosureRejectsNonGET(t *testing.T) {
	h := NewRideDisclosureHandler()
	recorder := httptest.NewRecorder()

	h.ListExplanations(recorder, disclosureRequest(http.MethodPost, "driver-1"))

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", recorder.Code)
	}
}

// Pengemudi yang sah menerima SELURUH katalog.
func TestRideDisclosureReturnsFullCatalog(t *testing.T) {
	h := NewRideDisclosureHandler()
	recorder := httptest.NewRecorder()

	h.ListExplanations(recorder, disclosureRequest(http.MethodGet, "driver-1"))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}

	var payload struct {
		Data struct {
			Explanations []domain.RideRestrictionNotice `json:"explanations"`
			Count        int                            `json:"count"`
			AppealPath   string                         `json:"appeal_path"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("respons bukan JSON yang diharapkan: %v — body: %s", err, recorder.Body.String())
	}

	want := len(domain.RideRestrictionExplanations())
	if payload.Data.Count != want {
		t.Fatalf("count = %d, want %d", payload.Data.Count, want)
	}
	if len(payload.Data.Explanations) != want {
		t.Fatalf("explanations = %d, want %d", len(payload.Data.Explanations), want)
	}
	if payload.Data.AppealPath == "" {
		t.Fatal("appeal_path kosong; klien akan mengarang jalur keberatannya sendiri")
	}

	for _, notice := range payload.Data.Explanations {
		if notice.Code == "" || notice.Message == "" {
			t.Fatalf("notice tidak lengkap: %+v", notice)
		}
		if notice.Appealable && notice.AppealPath == "" {
			t.Fatalf("kode %q dapat diajukan keberatan tetapi tidak menyebut jalurnya", notice.Code)
		}
	}
}
