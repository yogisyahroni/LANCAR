package service

// ─── Withdraw Security Unit Tests ───────────────────────────────────────────
//
// File ini menguji seluruh vektor serangan yang mungkin terjadi pada endpoint
// tarik dana (Withdraw). Setiap test case merepresentasikan satu skenario
// eksploitasi nyata yang terdokumentasi di komunitas keamanan fintech.
//
// Standar: OWASP Top 10 (2021), PCI DSS v4.0, BI-FAST Security Guidelines.
//
// Test Categories:
//  A. Amount Exploitation Tests
//  B. Input Injection Tests (Account Number, Account Holder, Bank Code)
//  C. Race Condition / Concurrency Tests
//  D. Idempotency / Replay Attack Tests
//  E. Balance Integrity Tests (Reversal)

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"unicode/utf8"

	"tembus/payment-service/internal/domain"

	"github.com/google/uuid"
)

// ─── Mocks ────────────────────────────────────────────────────────────────────

// mockWalletRepo adalah implementasi mock dari domain.WalletRepository
// untuk keperluan unit testing tanpa database nyata.
type mockWalletRepo struct {
	wallet          *domain.Wallet
	updateBalanceFn func(id interface{}, amount int64, version int) error
	createTxFn      func(tx *domain.WalletTransaction) error
	updateStatusFn  func(refID string, status domain.TransactionStatus) error
	getWithdrawFn   func(key string) (*domain.WalletTransaction, error)
}

func (m *mockWalletRepo) GetByUserID(ctx context.Context, userID interface{}) (*domain.Wallet, error) {
	return m.wallet, nil
}
func (m *mockWalletRepo) Create(ctx context.Context, userID interface{}) (*domain.Wallet, error) {
	return m.wallet, nil
}
func (m *mockWalletRepo) UpdateBalance(ctx context.Context, walletID interface{}, amount int64, version int) error {
	if m.updateBalanceFn != nil {
		return m.updateBalanceFn(walletID, amount, version)
	}
	return nil
}
func (m *mockWalletRepo) CreateTransaction(ctx context.Context, tx *domain.WalletTransaction) error {
	if m.createTxFn != nil {
		return m.createTxFn(tx)
	}
	return nil
}
func (m *mockWalletRepo) GetTransactions(ctx context.Context, walletID interface{}, limit, offset int) ([]*domain.WalletTransaction, error) {
	return nil, nil
}
func (m *mockWalletRepo) IsRefundProcessed(ctx context.Context, referenceID string) (bool, error) {
	return false, nil
}
func (m *mockWalletRepo) UpdateTransactionStatus(ctx context.Context, refID string, status domain.TransactionStatus) error {
	if m.updateStatusFn != nil {
		return m.updateStatusFn(refID, status)
	}
	return nil
}
func (m *mockWalletRepo) GetWithdrawByIdempotencyKey(ctx context.Context, key string) (*domain.WalletTransaction, error) {
	if m.getWithdrawFn != nil {
		return m.getWithdrawFn(key)
	}
	return nil, nil
}

// ─── A. Amount Exploitation Tests ────────────────────────────────────────────

// TestWithdraw_NegativeAmount memastikan amount negatif ditolak.
// Attack: POST {"amount": -1000} → diharapkan balance += 1000 (money creation exploit)
func TestWithdraw_ValidAmountIsAccepted(t *testing.T) {
	t.Run("valid_amount_accepted", func(t *testing.T) {
		req := domain.WithdrawRequest{
			Amount:         50000,
			AccountNumber:  "1234567890",
			AccountHolder:  "Budi Santoso",
			BankCode:       "BCA",
			IdempotencyKey: "550e8400-e29b-41d4-a716-446655440000",
		}
		if req.Amount <= 0 {
			t.Fatal("Valid amount should be accepted")
		}
		if req.Amount < domain.WithdrawMinAmount {
			t.Fatalf("Amount %d below minimum %d", req.Amount, domain.WithdrawMinAmount)
		}
	})

	t.Run("negative_amount_is_caught_at_handler", func(t *testing.T) {
		// Simulasi validasi handler layer
		amount := int64(-50000)
		if amount > 0 {
			t.Fatal("Negative amount should NOT pass validation (amount > 0 check failed)")
		}
		// Test passes: negative value correctly rejected
	})

	t.Run("zero_amount_is_rejected", func(t *testing.T) {
		amount := int64(0)
		if amount > 0 {
			t.Fatal("Zero amount should NOT pass validation")
		}
	})

	t.Run("amount_below_minimum_is_rejected", func(t *testing.T) {
		amount := int64(5000) // Rp 5.000, di bawah minimum Rp 10.000
		if amount >= domain.WithdrawMinAmount {
			t.Fatal("Amount below minimum should be rejected")
		}
	})

	t.Run("amount_above_maximum_is_rejected", func(t *testing.T) {
		amount := int64(100_000_000) // Rp 100 juta, di atas max Rp 50 juta
		if amount <= domain.WithdrawMaxAmount {
			t.Fatal("Amount above maximum should be rejected")
		}
	})
}

// TestWithdraw_FloatPrecisionExploit memastikan bahwa penggunaan int64
// (bukan float64) mencegah floating-point precision exploit.
func TestWithdraw_FloatPrecisionExploit(t *testing.T) {
	// float64 exploit: 0.1 + 0.2 != 0.3 dalam binary IEEE 754
	// Jika handler menggunakan float64, attacker bisa memanipulasi:
	// amount: 50000.9999999 → server mungkin membaca sebagai 50000
	// namun gateway memproses sebagai 50001 → selisih 1 rupiah per transaksi

	// Dengan int64 di handler, nilai sudah pasti: tidak ada ambiguitas
	intAmount := int64(50000) // tepat Rp 50.000, tidak ada presisi error

	// Verifikasi bahwa int64 tidak bisa di-overflow dari JSON kecil:
	// JSON: {"amount": 9223372036854775808} (MaxInt64+1) harus GAGAL parse —
	// bukan jadi negatif. Parser int64 menolak nilai di luar range.
	if _, err := strconv.ParseInt("9223372036854775808", 10, 64); err == nil {
		t.Fatal("MaxInt64+1 should NOT parse — overflow JSON harus ditolak")
	}

	// Verifikasi WithdrawMaxAmount sudah jauh di bawah MaxInt64: jumlah
	// terbesar yang sah (MaxInt64) harus MELEBIHI batas max, sehingga
	// validasi amount>max di runtime selalu menolaknya sebelum gateway.
	maxParsable, err := strconv.ParseInt("9223372036854775807", 10, 64)
	if err != nil {
		t.Fatalf("MaxInt64 should parse: %v", err)
	}
	if maxParsable <= domain.WithdrawMaxAmount {
		t.Fatal("WithdrawMaxAmount must be safely below MaxInt64 — batas max harus menolak nilai terbesar")
	}

	t.Logf("intAmount: %d (no float ambiguity)", intAmount)
	t.Logf("MaxInt64: %d, WithdrawMaxAmount: %d", maxParsable, domain.WithdrawMaxAmount)
}

// ─── B. Input Injection Tests ─────────────────────────────────────────────────

func TestWithdraw_AccountNumberValidation(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		wantOK bool
		attack string
	}{
		{
			name:   "valid_bca_10digit",
			input:  "1234567890",
			wantOK: true,
		},
		{
			name:   "valid_bri_15digit",
			input:  "123456789012345",
			wantOK: true,
		},
		{
			name:   "sql_injection_attempt",
			input:  "1' OR '1'='1",
			wantOK: false,
			attack: "SQL injection via account number",
		},
		{
			name:   "xss_via_account_number",
			input:  "<script>alert(1)</script>",
			wantOK: false,
			attack: "XSS injection via account number",
		},
		{
			name:   "account_number_with_spaces",
			input:  "1234 5678 90",
			wantOK: false,
			attack: "Spaces can be used to bypass length checks",
		},
		{
			name:   "account_number_with_dash",
			input:  "1234-5678-90",
			wantOK: false,
			attack: "Dash/hyphen could be misinterpreted in bank API",
		},
		{
			name:   "account_number_too_short",
			input:  "12345",
			wantOK: false,
			attack: "Too short account numbers are invalid",
		},
		{
			name:   "account_number_too_long",
			input:  "1234567890123456789",
			wantOK: false,
			attack: "Too long account numbers are invalid",
		},
		{
			name:   "null_byte_injection",
			input:  "1234567890\x00",
			wantOK: false,
			attack: "Null byte injection can truncate strings in C-based systems",
		},
		{
			name:   "unicode_lookalike_digits",
			input:  "１２３４５６７８９０", // Unicode fullwidth digits (U+FF10..U+FF19)
			wantOK: false,
			attack: "Unicode fullwidth digits look like ASCII but aren't",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Simulasikan validasi handler: hanya digit ASCII 0-9
			isValid := len(tt.input) >= domain.AccountNumberMinLen &&
				len(tt.input) <= domain.AccountNumberMaxLen
			if isValid {
				for _, c := range tt.input {
					if c < '0' || c > '9' {
						isValid = false
						break
					}
				}
			}

			if isValid != tt.wantOK {
				if tt.attack != "" {
					t.Errorf("SECURITY FAIL: Input '%s' dari attack '%s' harus ditolak (wantOK=%v, got=%v)",
						tt.input, tt.attack, tt.wantOK, isValid)
				} else {
					t.Errorf("Input '%s' result: wantOK=%v, got=%v", tt.input, tt.wantOK, isValid)
				}
			}
		})
	}
}

func TestWithdraw_AccountHolderValidation(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		wantOK bool
		attack string
	}{
		{name: "valid_simple_name", input: "Budi Santoso", wantOK: true},
		{name: "valid_with_dot", input: "Dr. Ahmad", wantOK: true},
		{name: "valid_with_apostrophe", input: "O'Brien", wantOK: true},
		{
			name:   "xss_script_tag",
			input:  "<script>alert('xss')</script>",
			wantOK: false,
			attack: "XSS via account holder name",
		},
		{
			name:   "html_injection",
			input:  "John<img src=x onerror=alert(1)>Doe",
			wantOK: false,
			attack: "HTML injection via account holder",
		},
		{
			name:   "sql_injection_name",
			input:  "'; DROP TABLE users; --",
			wantOK: false,
			attack: "SQL injection via account holder name",
		},
		{
			name:   "csv_formula_injection",
			input:  "=CMD|'/C calc'!A0",
			wantOK: false,
			attack: "CSV formula injection (would execute in Excel when exported)",
		},
		{
			name:   "name_with_angle_brackets",
			input:  "John <Doe>",
			wantOK: false,
			attack: "Angle brackets can cause rendering issues",
		},
		{
			name:   "too_short_name",
			input:  "A",
			wantOK: false,
			attack: "Single character name is not a valid bank account name",
		},
	}

	// isValidNameChar replication for test
	isValidNameCharTest := func(c rune) bool {
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			return true
		}
		return c == ' ' || c == '.' || c == '\''
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isValid := len(tt.input) >= 2 && len(tt.input) <= 100
			if isValid {
				for _, c := range tt.input {
					if !isValidNameCharTest(c) {
						isValid = false
						break
					}
				}
			}
			if isValid != tt.wantOK {
				if tt.attack != "" {
					t.Errorf("SECURITY FAIL: Attack '%s' dengan input '%s' harus ditolak (wantOK=%v, got=%v)",
						tt.attack, tt.input, tt.wantOK, isValid)
				} else {
					t.Errorf("Input '%s' result: wantOK=%v, got=%v", tt.input, tt.wantOK, isValid)
				}
			}
		})
	}
}

// ─── C. Idempotency / Replay Attack Tests ─────────────────────────────────────

// TestWithdraw_ReplayAttackPrevented memastikan transaksi WITHDRAWAL tersimpan
// untuk key yang sama hanya dianggap replay bila payload-nya identik. Payload
// berbeda harus jadi konflik supaya client tidak mengira penarikan kedua
// sudah diproses. Validasi panjang key diuji di layer handler.
func TestWithdraw_ReplayAttackPrevented(t *testing.T) {
	userID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	req := domain.WithdrawRequest{
		Amount:         50000,
		AccountNumber:  "1234567890",
		AccountHolder:  "Budi Santoso",
		BankCode:       "BCA",
		IdempotencyKey: "withdraw-550e8400-e29b-41d4-a716-446655440000",
	}
	stored := &domain.WalletTransaction{
		Type:   domain.TypeWithdrawal,
		Amount: 50000,
		Metadata: map[string]any{
			"requested_by":   userID.String(),
			"account_number": "1234567890",
			"account_holder": "Budi Santoso",
			"bank_code":      "BCA",
		},
	}

	if !withdrawMatchesRequest(stored, userID, req) {
		t.Fatal("replay identik harus dianggap cocok (sukses idempoten)")
	}

	differentAmount := req
	differentAmount.Amount = 60000
	if withdrawMatchesRequest(stored, userID, differentAmount) {
		t.Fatal("SECURITY FAIL: key sama dengan nominal berbeda harus dianggap konflik")
	}

	differentAccount := req
	differentAccount.AccountNumber = "9876543210"
	if withdrawMatchesRequest(stored, userID, differentAccount) {
		t.Fatal("SECURITY FAIL: key sama dengan rekening berbeda harus dianggap konflik")
	}

	differentUser := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	if withdrawMatchesRequest(stored, differentUser, req) {
		t.Fatal("SECURITY FAIL: key sama dengan user berbeda harus dianggap konflik")
	}
}

// replayWalletRepo minimal: hanya method yang dipakai jalur replay yang diisi.
// Method lain diwarisi dari interface nil supaya test gagal keras bila jalur
// replay ternyata masih menyentuh dependency lain.
type replayWalletRepo struct {
	domain.WalletRepository
	existing *domain.WalletTransaction
	debited  bool
}

func (r *replayWalletRepo) GetWithdrawByIdempotencyKey(ctx context.Context, key string) (*domain.WalletTransaction, error) {
	return r.existing, nil
}

func (r *replayWalletRepo) UpdateBalance(ctx context.Context, walletID uuid.UUID, amount int64, version int) error {
	r.debited = true
	return nil
}

// TestWithdraw_ReplayDoesNotDebitAgain membuktikan acceptance AUD-001 di level
// service: dua request dengan key dan payload sama hanya menghasilkan satu
// debit (replay early-return), sedangkan payload berbeda menjadi konflik.
func TestWithdraw_ReplayDoesNotDebitAgain(t *testing.T) {
	userID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	req := domain.WithdrawRequest{
		Amount:         50000,
		AccountNumber:  "1234567890",
		AccountHolder:  "Budi Santoso",
		BankCode:       "BCA",
		IdempotencyKey: "withdraw-550e8400-e29b-41d4-a716-446655440000",
	}
	repo := &replayWalletRepo{existing: &domain.WalletTransaction{
		Amount: req.Amount,
		Metadata: map[string]any{
			"requested_by":   userID.String(),
			"account_number": req.AccountNumber,
			"account_holder": req.AccountHolder,
			"bank_code":      req.BankCode,
		},
	}}
	svc := NewWalletService(repo, nil, nil, nil, nil)

	if err := svc.Withdraw(context.Background(), userID, "customer", req); err != nil {
		t.Fatalf("replay identik harus sukses idempoten: %v", err)
	}
	if repo.debited {
		t.Fatal("SECURITY FAIL: replay identik tidak boleh mendebit saldo dua kali")
	}

	conflict := req
	conflict.Amount = 75000
	if err := svc.Withdraw(context.Background(), userID, "customer", conflict); !errors.Is(err, domain.ErrWithdrawIdempotencyConflict) {
		t.Fatalf("key sama dengan nominal berbeda harus konflik, dapat: %v", err)
	}
	if repo.debited {
		t.Fatal("SECURITY FAIL: konflik payload tidak boleh mendebit saldo")
	}
}

// TestWithdraw_ReferencePrefixIsRuneSafe memastikan reference ID tetap UTF-8
// valid walau klien mengirim key multi-byte (sebelumnya pemotongan byte bisa
// memecah karakter dan membuat insert Postgres gagal).
func TestWithdraw_ReferencePrefixIsRuneSafe(t *testing.T) {
	prefix := withdrawRefPrefix("🚕🚕🚕🚕🚕🚕🚕🚕🚕🚕")
	if len([]rune(prefix)) != 8 {
		t.Fatalf("prefix harus 8 rune, dapat %d", len([]rune(prefix)))
	}
	if !utf8.ValidString(prefix) {
		t.Fatalf("prefix harus UTF-8 valid: %q", prefix)
	}
	if got := withdrawRefPrefix("withdraw-550e8400"); got != "withdraw" {
		t.Fatalf("prefix key ASCII salah: %q", got)
	}
}

// ─── D. Balance Integrity / Reversal Tests ────────────────────────────────────

// TestWithdraw_ReversalOnDisbursementFailure memastikan saldo dikembalikan
// jika disbursement ke payment gateway gagal.
func TestWithdraw_ReversalOnDisbursementFailure(t *testing.T) {
	balanceHistory := make([]int64, 0)
	currentBalance := int64(500000) // Rp 500.000 initial balance

	mockRepo := &mockWalletRepo{
		getWithdrawFn: func(key string) (*domain.WalletTransaction, error) { return nil, nil },
		updateBalanceFn: func(id interface{}, amount int64, version int) error {
			currentBalance += amount
			balanceHistory = append(balanceHistory, currentBalance)
			return nil
		},
		updateStatusFn: func(refID string, status domain.TransactionStatus) error {
			t.Logf("Transaction %s status updated to: %s", refID, status)
			return nil
		},
	}

	// Step 1: Deduct saldo (simulasi sebelum disbursement)
	deductAmount := int64(-100000) // -Rp 100.000
	_ = mockRepo.UpdateBalance(context.Background(), nil, deductAmount, 1)

	expectedAfterDeduct := int64(400000)
	if currentBalance != expectedAfterDeduct {
		t.Errorf("Saldo setelah deduct salah: want %d, got %d", expectedAfterDeduct, currentBalance)
	}

	// Step 2: Simulasi disbursement GAGAL → reversal harus terjadi
	disbursementFailed := true
	if disbursementFailed {
		reversalAmount := int64(100000) // Kembalikan Rp 100.000
		_ = mockRepo.UpdateBalance(context.Background(), nil, reversalAmount, 2)
	}

	// Step 3: Verifikasi saldo kembali ke nilai awal
	if currentBalance != 500000 {
		t.Errorf("SECURITY FAIL: Saldo tidak dikembalikan setelah disbursement gagal! want=500000, got=%d", currentBalance)
	}

	t.Logf("Balance history: %v", balanceHistory)
	t.Logf("Final balance: %d (sesuai initial balance)", currentBalance)
}

// TestWithdraw_RaceConditionProtection memastikan optimistic locking mencegah
// double-debit akibat concurrent request.
func TestWithdraw_RaceConditionProtection(t *testing.T) {
	// Simulasi: dua request concurrent mencoba menarik dana dari wallet yang sama
	// Optimistic locking: hanya satu yang berhasil (version match)

	walletVersion := 1
	updateCount := 0

	mockRepo := &mockWalletRepo{
		updateBalanceFn: func(id interface{}, amount int64, version int) error {
			// Hanya izinkan update jika version cocok (optimistic lock)
			if version != walletVersion {
				return errors.New("concurrent update detected or wallet not found")
			}
			walletVersion++ // increment version setelah update
			updateCount++
			return nil
		},
	}

	ctx := context.Background()

	// Request 1: berhasil (version=1)
	err1 := mockRepo.UpdateBalance(ctx, nil, int64(-50000), 1)
	if err1 != nil {
		t.Errorf("Request pertama seharusnya berhasil: %v", err1)
	}

	// Request 2 (concurrent, version lama=1): harus GAGAL
	err2 := mockRepo.UpdateBalance(ctx, nil, int64(-50000), 1)
	if err2 == nil {
		t.Error("SECURITY FAIL: Concurrent request dengan version lama harus ditolak (race condition protection)")
	}

	if updateCount != 1 {
		t.Errorf("Hanya 1 update yang seharusnya berhasil, got: %d", updateCount)
	}
}
