package provider

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"tembus/integration-gateway/internal/domain"
)

type midtransPayoutTransport struct{}

func (midtransPayoutTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{"status":"pending"}`)),
		Request:    req,
	}, nil
}

func TestMidtransDisbursementSuccessStaysCompleted(t *testing.T) {
	t.Setenv("MIDTRANS_IRIS_API_KEY", "test-iris-key")
	prov := NewMidtransProvider()
	prov.httpClient = &http.Client{Transport: midtransPayoutTransport{}}

	resp, err := prov.CreateDisbursement(context.Background(), domain.DisbursementRequest{
		ReferenceID: "wd-1", Amount: 1000, BeneficiaryName: "Budi",
		BeneficiaryAccount: "123", BeneficiaryBank: "BCA",
	})
	if err != nil {
		t.Fatalf("CreateDisbursement: %v", err)
	}
	if resp.Status != domain.DisbursementStatusCompleted {
		t.Fatalf("status = %q, want completed so legacy consumers keep finalizing", resp.Status)
	}
}
