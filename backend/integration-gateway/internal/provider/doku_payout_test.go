package provider

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"tembus/integration-gateway/internal/domain"
)

type dokuPayoutStub struct {
	t           *testing.T
	clientID    string
	secret      string
	key         *rsa.PrivateKey
	mu          sync.Mutex
	tokenCalls  int
	lastInquiry map[string]any
	lastPay     map[string]any
	payCode     string
	payHTTP     int
	statusBody  string
}

func newDokuPayoutStub(t *testing.T) (*dokuPayoutStub, *DokuProvider) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	path := filepath.Join(t.TempDir(), "doku.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if err := os.WriteFile(path, pemBytes, 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	t.Setenv("DOKU_PRIVATE_KEY", "")
	t.Setenv("DOKU_PRIVATE_KEY_PATH", path)
	t.Setenv("DOKU_SANDBOX_CLIENT_ID", "")
	t.Setenv("DOKU_SANDBOX_SECRET_KEY", "")
	t.Setenv("DOKU_PAYOUT_CHANNEL_ID", "")
	t.Setenv("DOKU_PAYOUT_CUSTOMER_NUMBER", "")
	t.Setenv("DOKU_PAYOUT_CHANNEL_CODE", "")
	t.Setenv("DOKU_SENDER_FIRST_NAME", "")
	t.Setenv("DOKU_SENDER_LAST_NAME", "")
	t.Setenv("DOKU_SENDER_PERSONAL_ID", "")
	t.Setenv("DOKU_SENDER_PERSONAL_ID_TYPE", "")
	t.Setenv("DOKU_SENDER_COUNTRY_CODE", "")

	stub := &dokuPayoutStub{t: t, clientID: "client-1", secret: "secret-1", key: key,
		payCode: "2004300", payHTTP: http.StatusOK}
	srv := httptest.NewServer(http.HandlerFunc(stub.handle))
	t.Cleanup(srv.Close)
	prov := &DokuProvider{baseURL: srv.URL, clientID: stub.clientID, secret: stub.secret,
		env: "production", client: srv.Client()}
	return stub, prov
}

func (s *dokuPayoutStub) handle(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	switch r.URL.Path {
	case dokuTokenPath:
		s.tokenCalls++
		if r.Header.Get("X-CLIENT-KEY") != s.clientID {
			s.t.Errorf("token X-CLIENT-KEY = %q", r.Header.Get("X-CLIENT-KEY"))
		}
		ts := r.Header.Get("X-TIMESTAMP")
		digest := sha256.Sum256([]byte(s.clientID + "|" + ts))
		sig, err := base64.StdEncoding.DecodeString(r.Header.Get("X-SIGNATURE"))
		if err != nil || rsa.VerifyPKCS1v15(&s.key.PublicKey, crypto.SHA256, digest[:], sig) != nil {
			s.t.Errorf("token signature invalid: %v", err)
		}
		if string(body) != `{"grantType":"client_credentials"}` {
			s.t.Errorf("token body = %s", body)
		}
		_, _ = w.Write([]byte(`{"responseCode":"2007300","accessToken":"tok-1","tokenType":"Bearer","expiresIn":"900"}`))
	case dokuInquiryPath:
		s.verifySnap(r, body, "tok-1")
		_ = json.Unmarshal(body, &s.lastInquiry)
		_, _ = w.Write([]byte(`{"responseCode":"2004200","sessionId":"sess-1"}`))
	case dokuTransferPath:
		s.verifySnap(r, body, "tok-1")
		_ = json.Unmarshal(body, &s.lastPay)
		w.WriteHeader(s.payHTTP)
		_, _ = w.Write([]byte(`{"responseCode":"` + s.payCode + `","referenceNo":"ref-1"}`))
	case dokuStatusPath:
		s.verifySnap(r, body, "tok-1")
		_, _ = w.Write([]byte(s.statusBody))
	default:
		s.t.Errorf("unexpected DOKU path %s", r.URL.Path)
		http.NotFound(w, r)
	}
}

func (s *dokuPayoutStub) verifySnap(r *http.Request, body []byte, token string) {
	if r.Header.Get("Authorization") != "Bearer "+token {
		s.t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
	}
	if r.Header.Get("X-PARTNER-ID") != s.clientID {
		s.t.Errorf("X-PARTNER-ID = %q", r.Header.Get("X-PARTNER-ID"))
	}
	if r.Header.Get("CHANNEL-ID") == "" {
		s.t.Error("CHANNEL-ID missing")
	}
	if r.Header.Get("X-EXTERNAL-ID") == "" {
		s.t.Error("X-EXTERNAL-ID missing")
	}
	ts := r.Header.Get("X-TIMESTAMP")
	digest := sha256.Sum256(body)
	toSign := "POST:" + r.URL.Path + ":" + token + ":" +
		strings.ToLower(hex.EncodeToString(digest[:])) + ":" + ts
	mac := hmac.New(sha512.New, []byte(s.secret))
	_, _ = mac.Write([]byte(toSign))
	want := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if r.Header.Get("X-SIGNATURE") != want {
		s.t.Errorf("snap signature mismatch on %s", r.URL.Path)
	}
}

func dokuPayoutRequest() domain.DisbursementRequest {
	return domain.DisbursementRequest{
		ReferenceID:          "wd-1",
		Amount:               50000,
		BeneficiaryName:      "Budi Santoso",
		BeneficiaryAccount:   "1234567890",
		BeneficiaryBank:      "BCA",
		BeneficiaryPhone:     "081234567890",
		SenderFirstName:      "Lancar",
		SenderLastName:       "Ops",
		SenderPersonalID:     "3201010101010001",
		SenderPersonalIDType: "KTP",
	}
}

func TestDokuPayoutInquiryAndTransferCompleted(t *testing.T) {
	stub, prov := newDokuPayoutStub(t)
	resp, err := prov.CreateDisbursement(context.Background(), dokuPayoutRequest())
	if err != nil {
		t.Fatalf("CreateDisbursement: %v", err)
	}
	if resp.Status != domain.DisbursementStatusCompleted || resp.ReferenceID != "ref-1" {
		t.Fatalf("unexpected response %+v", resp)
	}
	if stub.tokenCalls != 1 {
		t.Fatalf("expected cached single token call, got %d", stub.tokenCalls)
	}
	inquiry := stub.lastInquiry
	if inquiry["beneficiaryBankCode"] != "014" || inquiry["customerNumber"] != "081234567890" {
		t.Errorf("inquiry mapping wrong: %+v", inquiry)
	}
	if amount, ok := inquiry["amount"].(map[string]any); !ok || amount["value"] != "50000.00" || amount["currency"] != "IDR" {
		t.Errorf("inquiry amount wrong: %+v", inquiry["amount"])
	}
	pay := stub.lastPay
	if pay["sessionId"] != "sess-1" || pay["partnerReferenceNo"] != "wd-1" ||
		pay["beneficiaryBankCode"] != "014" || pay["beneficiaryAccountNumber"] != "1234567890" {
		t.Errorf("transfer payload wrong: %+v", pay)
	}
	info, _ := pay["additionalInfo"].(map[string]any)
	want := map[string]string{
		"beneficiaryFirstName": "Budi", "beneficiaryLastName": "Santoso",
		"beneficiaryPhoneNumber": "081234567890", "beneficiaryAccountName": "Budi Santoso",
		"senderCountryCode": "ID", "senderFirstName": "Lancar", "senderLastName": "Ops",
		"senderPersonalId": "3201010101010001", "senderPersonalIdType": "KTP",
	}
	for k, v := range want {
		if info[k] != v {
			t.Errorf("additionalInfo[%s] = %v, want %s", k, info[k], v)
		}
	}
}

func TestDokuPayoutPendingAndFailureMapping(t *testing.T) {
	stub, prov := newDokuPayoutStub(t)
	stub.payCode, stub.payHTTP = "2024300", http.StatusAccepted
	resp, err := prov.CreateDisbursement(context.Background(), dokuPayoutRequest())
	if err != nil || resp.Status != domain.DisbursementStatusPending {
		t.Fatalf("pending mapping: resp=%+v err=%v", resp, err)
	}

	stub.payCode, stub.payHTTP = "4034303", http.StatusForbidden
	if _, err := prov.CreateDisbursement(context.Background(), dokuPayoutRequest()); err == nil {
		t.Fatal("rejected transfer must return an error")
	}
}

func TestDokuPayoutEWalletUsesChannel07(t *testing.T) {
	stub, prov := newDokuPayoutStub(t)
	req := dokuPayoutRequest()
	req.BeneficiaryBank = "GOPAY"
	req.BeneficiaryAccount = "081234567890"
	if _, err := prov.CreateDisbursement(context.Background(), req); err != nil {
		t.Fatalf("CreateDisbursement: %v", err)
	}
	if stub.lastPay["beneficiaryBankCode"] != "GOPAY" {
		t.Errorf("e-wallet code = %v", stub.lastPay["beneficiaryBankCode"])
	}
	info, _ := stub.lastPay["additionalInfo"].(map[string]any)
	if info["channelCode"] != "07" {
		t.Errorf("e-wallet channelCode = %v", info["channelCode"])
	}
}

func TestDokuPayoutFailsClosedWithoutPrivateKeyOrSender(t *testing.T) {
	_, prov := newDokuPayoutStub(t)
	t.Setenv("DOKU_PRIVATE_KEY_PATH", "")
	prov.payoutKeyDone = false
	if _, err := prov.CreateDisbursement(context.Background(), dokuPayoutRequest()); err == nil ||
		!strings.Contains(err.Error(), "DOKU_PRIVATE_KEY") {
		t.Fatalf("expected missing private key error, got %v", err)
	}

	stub, prov2 := newDokuPayoutStub(t)
	req := dokuPayoutRequest()
	req.BeneficiaryBank = "BANK TIDAK ADA"
	if _, err := prov2.CreateDisbursement(context.Background(), req); err == nil {
		t.Fatal("unknown bank must fail closed")
	}
	req = dokuPayoutRequest()
	req.SenderPersonalID = ""
	if _, err := prov2.CreateDisbursement(context.Background(), req); err == nil {
		t.Fatal("missing sender identity must fail closed")
	}
	if stub.tokenCalls != 0 {
		t.Fatal("validation failures must not request a B2B token")
	}
}

func TestDokuQueryDisbursementMapping(t *testing.T) {
	stub, prov := newDokuPayoutStub(t)
	for body, want := range map[string]string{
		`{"responseCode":"2005500","latestTransactionStatus":"00","originalReferenceNo":"ref-9"}`: domain.DisbursementStatusCompleted,
		`{"responseCode":"2005500","latestTransactionStatus":"03"}`:                               domain.DisbursementStatusPending,
		`{"responseCode":"2005500","latestTransactionStatus":"04"}`:                               domain.DisbursementStatusRefunded,
		`{"responseCode":"2005500","latestTransactionStatus":"06"}`:                               domain.DisbursementStatusFailed,
	} {
		stub.statusBody = body
		resp, err := prov.QueryDisbursement(context.Background(), domain.DisbursementQuery{
			ReferenceID: "wd-1", BeneficiaryAccount: "1234567890", BeneficiaryBank: "BCA",
		})
		if err != nil || resp.Status != want {
			t.Fatalf("status mapping for %s: resp=%+v err=%v", body, resp, err)
		}
	}
	if _, err := prov.QueryDisbursement(context.Background(), domain.DisbursementQuery{ReferenceID: "wd-1"}); err == nil {
		t.Fatal("query without beneficiary context must fail closed")
	}
}
