package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Handler BNPL tidak memeriksa `r.Method`, dan rutenya didaftarkan lewat
// `mux.HandleFunc` yang menerima metode apa pun. Akibatnya `GET` pada endpoint
// mutasi masuk ke logika pinjaman, dan `POST` pada endpoint pembacaan ikut
// diproses sebagai pembacaan.
//
// Kontrak OpenAPI mencatat `POST /api/v1/bnpl/loans/{id}` karena generator
// (scripts/api/generate_payment_openapi.py:106-119) menyimpulkan metode dari guard
// di body handler; tanpa guard ia menulis `post` + `x-method-source: unverified`.
// Jadi sumber kebenaran metodenya ada di handler, bukan di JSON hasil bangkitan.
//
// Test ini menuntut guard itu ada, sehingga kontrak bisa diverifikasi, bukan
// ditebak.
func TestBnplHandlersRejectWrongMethod(t *testing.T) {
	h := NewBnplHandler(nil)

	cases := []struct {
		name    string
		path    string
		wrong   string
		handler http.HandlerFunc
	}{
		{"check-eligibility", "/api/v1/bnpl/eligibility", http.MethodGet, h.CheckEligibility},
		{"create-loan", "/api/v1/bnpl/loans", http.MethodGet, h.CreateLoan},
		{"cancel-loan", "/api/v1/bnpl/loans/11111111-1111-4111-8111-111111111111/cancel", http.MethodGet, h.CancelLoan},
		{"disburse", "/api/internal/bnpl/loans/11111111-1111-4111-8111-111111111111/disbursements", http.MethodGet, h.Disburse},
		{"repay-installment", "/api/internal/bnpl/loans/11111111-1111-4111-8111-111111111111/installments/22222222-2222-4222-8222-222222222222/payments", http.MethodGet, h.RepayInstallment},
		{"mark-overdue", "/api/internal/bnpl/loans/11111111-1111-4111-8111-111111111111/installments/22222222-2222-4222-8222-222222222222/overdue", http.MethodGet, h.MarkOverdue},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.wrong, tc.path, strings.NewReader(""))
			req.Header.Set("X-User-ID", "11111111-1111-4111-8111-111111111111")
			rec := httptest.NewRecorder()

			tc.handler(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s diterima dengan status %d, want 405", tc.wrong, tc.path, rec.Code)
			}
		})
	}
}

// Sisi sebaliknya: GetLoan adalah pembacaan, jadi GET harus lolos gerbang metode
// dan POST harus ditolak. Kontrak saat ini mencatatnya POST — itu yang keliru.
func TestGetLoanIsReadOnlyGet(t *testing.T) {
	h := NewBnplHandler(nil)

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/bnpl/loans/11111111-1111-4111-8111-111111111111", nil)
	getReq.Header.Set("X-User-ID", "11111111-1111-4111-8111-111111111111")
	getRec := httptest.NewRecorder()
	h.GetLoan(getRec, getReq)
	if getRec.Code == http.StatusMethodNotAllowed {
		t.Fatalf("GET ditolak 405 pada GetLoan padahal itu metode yang benar")
	}

	postReq := httptest.NewRequest(http.MethodPost, "/api/v1/bnpl/loans/11111111-1111-4111-8111-111111111111", strings.NewReader("{}"))
	postReq.Header.Set("X-User-ID", "11111111-1111-4111-8111-111111111111")
	postRec := httptest.NewRecorder()
	h.GetLoan(postRec, postReq)
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST diterima pada GetLoan dengan status %d, want 405", postRec.Code)
	}
}
