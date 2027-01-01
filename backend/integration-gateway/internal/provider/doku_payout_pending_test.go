package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"tembus/integration-gateway/internal/domain"
)

func TestDokuTransferStatusPendingBranches(t *testing.T) {
	cases := []struct {
		name       string
		httpStatus int
		code       string
		want       string
		wantErr    bool
	}{
		{"paid", http.StatusOK, dokuCodeTransferPaid, domain.DisbursementStatusCompleted, false},
		{"accepted pending", http.StatusAccepted, dokuCodeTransferPending, domain.DisbursementStatusPending, false},
		{"duplicate reference", http.StatusConflict, dokuCodeDuplicateRef, domain.DisbursementStatusPending, false},
		{"timeout code", http.StatusGatewayTimeout, dokuCodeTransferTimeout, domain.DisbursementStatusPending, false},
		{"server error empty body", http.StatusInternalServerError, "", domain.DisbursementStatusPending, false},
		{"2xx without paid", http.StatusOK, "", domain.DisbursementStatusPending, false},
		{"rejected 4xx", http.StatusForbidden, "4034303", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := dokuTransferStatus(tc.httpStatus, dokuTransferResponse{ResponseCode: tc.code})
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got status %q", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("dokuTransferStatus(%d, %q) = %q, %v; want %q", tc.httpStatus, tc.code, got, err, tc.want)
			}
		})
	}
}

func newScriptedDokuProvider(t *testing.T, handle func(http.ResponseWriter, *http.Request)) *DokuProvider {
	t.Helper()
	_, prov := newDokuPayoutStub(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == dokuTokenPath {
			_, _ = w.Write([]byte(`{"responseCode":"2007300","accessToken":"tok-1","tokenType":"Bearer","expiresIn":"900"}`))
			return
		}
		handle(w, r)
	}))
	t.Cleanup(srv.Close)
	prov.baseURL = srv.URL
	return prov
}

func TestDokuPayoutInquiryWithoutSessionNeverTransfers(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"missing session", http.StatusOK, `{"responseCode":"2004200"}`},
		{"wrong code", http.StatusOK, `{"responseCode":"2004201","sessionId":"sess-1"}`},
		{"rejected inquiry", http.StatusForbidden, `{"responseCode":"4034200"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var transferCalls atomic.Int32
			prov := newScriptedDokuProvider(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case dokuInquiryPath:
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
				case dokuTransferPath:
					transferCalls.Add(1)
					w.WriteHeader(http.StatusOK)
				default:
					http.NotFound(w, r)
				}
			})
			if _, err := prov.CreateDisbursement(context.Background(), dokuPayoutRequest()); err == nil {
				t.Fatal("inquiry without valid session must fail closed")
			}
			if transferCalls.Load() != 0 {
				t.Fatalf("transfer called %d times without session", transferCalls.Load())
			}
		})
	}
}

func TestDokuPayoutTransferTransportErrorAfterSendStaysPending(t *testing.T) {
	var transferCalls atomic.Int32
	prov := newScriptedDokuProvider(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case dokuInquiryPath:
			_, _ = w.Write([]byte(`{"responseCode":"2004200","sessionId":"sess-1"}`))
		case dokuTransferPath:
			transferCalls.Add(1)
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Error("response writer cannot hijack")
				return
			}
			conn, _, err := hj.Hijack()
			if err != nil {
				t.Errorf("hijack: %v", err)
				return
			}
			_ = conn.Close()
		default:
			http.NotFound(w, r)
		}
	})
	resp, err := prov.CreateDisbursement(context.Background(), dokuPayoutRequest())
	if err != nil || resp == nil || resp.Status != domain.DisbursementStatusPending {
		t.Fatalf("transport error after send: resp=%+v err=%v", resp, err)
	}
	if transferCalls.Load() != 1 {
		t.Fatalf("transfer called %d times, want 1 without blind retry", transferCalls.Load())
	}
}
