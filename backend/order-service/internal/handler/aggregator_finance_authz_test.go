package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/handler"
)

// Lanjutan sapuan authz (AUTHZ-SWEEP butir 4). Sembilan handler aggregator-finance
// didaftarkan pada prefiks internal tetapi tidak memeriksa kunci internal sama sekali,
// sementara handler internal lain di service yang SAMA (refund, settlement, chargeback,
// reservasi, notifikasi, komunikasi) memeriksanya. Yang tidak bergerbang justru
// handler yang menyelesaikan uang: ApproveInvoice menyetujui invoice penagihan
// provider, ResolveClaim memutuskan klaim, UpdatePolicy mengubah kebijakan penagihan.
//
// Tidak ada gerbang global yang menyelamatkan: satu-satunya pembungkus di level mux
// adalah transactionLoadShedder.Wrap (pembatasan beban), bukan otorisasi.
//
// Penjagaan dua lapis seperti admin_money_authz_test.go: perilaku, dan sumber handler.

const aggregatorFinanceTestKey = "test-internal-key"

type fakeAggFinanceSvc struct {
	domain.AggregatorFinanceService
}

func (fakeAggFinanceSvc) CreateInvoice(context.Context, *domain.ProviderInvoice, []domain.ProviderInvoiceItem) error {
	return nil
}
func (fakeAggFinanceSvc) ReconcileInvoice(context.Context, uuid.UUID) (*domain.ProviderInvoice, error) {
	return &domain.ProviderInvoice{}, nil
}
func (fakeAggFinanceSvc) ApproveInvoice(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (fakeAggFinanceSvc) SubmitClaim(_ context.Context, c *domain.LogisticsExceptionClaim) (*domain.LogisticsExceptionClaim, error) {
	return c, nil
}
func (fakeAggFinanceSvc) ResolveClaim(context.Context, uuid.UUID, string) error { return nil }

type fakeAggFinanceRepo struct {
	domain.AggregatorFinanceRepository
}

func (fakeAggFinanceRepo) ListInvoices(context.Context, string, string, int, int) ([]*domain.ProviderInvoice, error) {
	return nil, nil
}
func (fakeAggFinanceRepo) ListPolicies(context.Context) ([]*domain.LogisticsExceptionPolicy, error) {
	return nil, nil
}
func (fakeAggFinanceRepo) CreateOrUpdatePolicy(context.Context, *domain.LogisticsExceptionPolicy) error {
	return nil
}
func (fakeAggFinanceRepo) ListClaims(context.Context, string, int, int) ([]*domain.LogisticsExceptionClaim, error) {
	return nil, nil
}

type aggregatorFinanceCase struct {
	name   string
	method string
	path   string
	body   string
	call   func(*handler.AggregatorFinanceHandler, http.ResponseWriter, *http.Request)
}

var aggregatorFinanceCases = []aggregatorFinanceCase{
	{"ImportInvoice", http.MethodPost, "/api/v1/internal/aggregator-finance/invoices", `{}`,
		func(h *handler.AggregatorFinanceHandler, w http.ResponseWriter, r *http.Request) {
			h.ImportInvoice(w, r)
		}},
	{"ListInvoices", http.MethodGet, "/api/v1/internal/aggregator-finance/invoices", ``,
		func(h *handler.AggregatorFinanceHandler, w http.ResponseWriter, r *http.Request) {
			h.ListInvoices(w, r)
		}},
	{"ReconcileInvoice", http.MethodPost, "/api/v1/internal/aggregator-finance/invoices/reconcile/11111111-1111-1111-1111-111111111111", ``,
		func(h *handler.AggregatorFinanceHandler, w http.ResponseWriter, r *http.Request) {
			h.ReconcileInvoice(w, r)
		}},
	{"ApproveInvoice", http.MethodPost, "/api/v1/internal/aggregator-finance/invoices/approve/11111111-1111-1111-1111-111111111111", `{}`,
		func(h *handler.AggregatorFinanceHandler, w http.ResponseWriter, r *http.Request) {
			h.ApproveInvoice(w, r)
		}},
	{"ListPolicies", http.MethodGet, "/api/v1/internal/aggregator-finance/policies", ``,
		func(h *handler.AggregatorFinanceHandler, w http.ResponseWriter, r *http.Request) {
			h.ListPolicies(w, r)
		}},
	{"UpdatePolicy", http.MethodPut, "/api/v1/internal/aggregator-finance/policies", `{}`,
		func(h *handler.AggregatorFinanceHandler, w http.ResponseWriter, r *http.Request) {
			h.UpdatePolicy(w, r)
		}},
	{"SubmitClaim", http.MethodPost, "/api/v1/internal/aggregator-finance/claims", `{}`,
		func(h *handler.AggregatorFinanceHandler, w http.ResponseWriter, r *http.Request) { h.SubmitClaim(w, r) }},
	{"ListClaims", http.MethodGet, "/api/v1/internal/aggregator-finance/claims", ``,
		func(h *handler.AggregatorFinanceHandler, w http.ResponseWriter, r *http.Request) { h.ListClaims(w, r) }},
	{"ResolveClaim", http.MethodPost, "/api/v1/internal/aggregator-finance/claims/resolve/11111111-1111-1111-1111-111111111111", `{"status":"APPROVED"}`,
		func(h *handler.AggregatorFinanceHandler, w http.ResponseWriter, r *http.Request) {
			h.ResolveClaim(w, r)
		}},
}

func newAggregatorFinanceHandlerForTest(t *testing.T) *handler.AggregatorFinanceHandler {
	t.Helper()
	t.Setenv("INTERNAL_API_KEY", aggregatorFinanceTestKey)
	return handler.NewAggregatorFinanceHandler(fakeAggFinanceSvc{}, fakeAggFinanceRepo{})
}

func TestAggregatorFinanceInternalRoutesRejectWithoutKey(t *testing.T) {
	h := newAggregatorFinanceHandlerForTest(t)

	for _, tc := range aggregatorFinanceCases {
		t.Run(tc.name+"/tanpa-kunci", func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			tc.call(h, rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401; tanpa kunci internal rute uang internal tidak boleh dijalankan", rec.Code)
			}
		})

		t.Run(tc.name+"/kunci-salah", func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("X-Internal-Api-Key", "kunci-yang-salah")
			rec := httptest.NewRecorder()
			tc.call(h, rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
		})

		t.Run(tc.name+"/kunci-benar", func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("X-Internal-Api-Key", aggregatorFinanceTestKey)
			rec := httptest.NewRecorder()
			tc.call(h, rec, req)

			if rec.Code == http.StatusUnauthorized {
				t.Fatalf("kunci yang benar ditolak (401); gate terlalu ketat")
			}
		})
	}
}

// Lapis kedua: setiap metode handler publik di berkas ini harus memakai gerbang.
// Diperiksa per-fungsi, bukan per-kemunculan kata, supaya menambah handler baru
// tanpa gerbang menggagalkan test alih-alih lolos diam-diam.
func TestEveryAggregatorFinanceHandlerUsesInternalGate(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("aggregator_finance_handler.go"))
	if err != nil {
		t.Fatalf("baca aggregator_finance_handler.go: %v", err)
	}
	text := string(source)

	const marker = "func (h *AggregatorFinanceHandler) "
	parts := strings.Split(text, marker)
	if len(parts) < 2 {
		t.Fatalf("tidak ada metode AggregatorFinanceHandler yang ditemukan")
	}

	for _, part := range parts[1:] {
		name := part[:strings.Index(part, "(")]
		// Helper gerbangnya sendiri bukan handler; ia justru yang dipanggil handler lain.
		if name == "requireInternal" {
			continue
		}
		end := strings.Index(part, "\nfunc ")
		if end < 0 {
			end = len(part)
		}
		body := part[:end]

		if !strings.Contains(body, "h.requireInternal(") {
			t.Fatalf("%s tidak memakai h.requireInternal; metode internal tanpa gerbang membuka rute uang", name)
		}
	}
}
