package infrastructure

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"tembus/order-service/internal/domain"
)

// AUD-009 butir 2: klien internal memanggil client.Do langsung, sehingga
// gangguan singkat di integration-gateway membuat cek tarif gagal padahal
// permintaannya bisa diulang dengan hasil yang sama.
//
// Hanya cek tarif yang diberi retry di berkas ini. Dua operasi lain sengaja
// tidak: CreateAWB membuat pengiriman nyata (idempotensi provider belum
// diverifikasi) dan SendWhatsApp membakar biaya per pesan tanpa kunci
// idempotensi sama sekali. Test di bawah mengunci batas itu pada sisi cek tarif.
func tariffClient(t *testing.T, handler http.HandlerFunc) (*IntegrationGatewayClient, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &IntegrationGatewayClient{baseURL: srv.URL, apiKey: "test-key", httpClient: srv.Client()}, srv
}

func tariffOK(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"data": map[string]any{
			"provider": "jne",
			"services": []map[string]any{
				{"service_code": "REG", "service_name": "Reguler", "tariff_gross": 12000, "estimated_days": "2-3"},
			},
		},
	})
}

func TestCheckTariffRetriesServerErrors(t *testing.T) {
	var calls atomic.Int32
	client, _ := tariffClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("cek tarif harus GET, dapat %s", r.Method)
		}
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		tariffOK(w)
	})

	result, err := client.CheckTariff(context.Background(), domain.CheckTariffRequest{
		Provider: "jne", OriginCode: "CGK", DestinationCode: "DPS", WeightKG: 1,
	})
	if err != nil {
		t.Fatalf("percobaan ulang seharusnya menyelamatkan cek tarif: %v", err)
	}
	if calls.Load() != 3 {
		t.Fatalf("gateway dipanggil %d kali, want 3 (dua gagal, satu berhasil)", calls.Load())
	}
	if len(result.Services) != 1 || result.Services[0].TariffGross != 12000 {
		t.Fatalf("hasil tarif tidak terbaca: %+v", result.Services)
	}
}

// Semua percobaan gagal harus menghasilkan galat. Mengembalikan tarif nol tanpa
// galat akan membuat ongkir tampak gratis.
func TestCheckTariffFailsAfterExhaustingAttempts(t *testing.T) {
	var calls atomic.Int32
	client, _ := tariffClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	})

	if _, err := client.CheckTariff(context.Background(), domain.CheckTariffRequest{
		Provider: "jne", OriginCode: "CGK", DestinationCode: "DPS", WeightKG: 1,
	}); err == nil {
		t.Fatal("semua percobaan gagal tetapi tidak ada galat")
	}
	if calls.Load() != 3 {
		t.Fatalf("gateway dipanggil %d kali, want 3", calls.Load())
	}
}

// 4xx adalah penolakan permintaan (mis. kode kota salah), bukan gangguan.
// Mengulangnya tidak mengubah hasil dan membebani gateway.
func TestCheckTariffDoesNotRetryClientErrors(t *testing.T) {
	var calls atomic.Int32
	client, _ := tariffClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	})

	if _, err := client.CheckTariff(context.Background(), domain.CheckTariffRequest{
		Provider: "jne", OriginCode: "XXX", DestinationCode: "YYY", WeightKG: 1,
	}); err == nil {
		t.Fatal("400 harus menghasilkan galat")
	}
	if calls.Load() != 1 {
		t.Fatalf("gateway dipanggil %d kali, want 1 (4xx tidak diulang)", calls.Load())
	}
}
