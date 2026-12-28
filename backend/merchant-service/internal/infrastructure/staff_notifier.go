package infrastructure

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"time"

	"tembus/merchant-service/internal/domain"
	"tembus/pkg/resilience"
)

const staffSMTPTimeout = 10 * time.Second

// staffSMTPBreaker guards the invite-email SMTP hop so an unreachable mail
// server cannot stall every staff invite until the OS TCP timeout.
var staffSMTPBreaker = resilience.NewCircuitBreaker(resilience.BreakerOptions{
	Name:             "smtp_staff_invite",
	FailureThreshold: 5,
	SuccessThreshold: 2,
	OpenTimeout:      30 * time.Second,
})

func recordStaffSMTPOutcome(err error) {
	if err != nil {
		staffSMTPBreaker.RecordFailure()
	} else {
		staffSMTPBreaker.RecordSuccess()
	}
	if staffSMTPBreaker.State() == "open" {
		slog.Warn("provider_circuit_open", "provider", "smtp", "breaker", staffSMTPBreaker.Name(), "state", staffSMTPBreaker.State())
	}
}

// staffSMTPSender is the testing seam; production uses the timeout-bounded
// dialer below because net/smtp.SendMail has no timeout of its own.
var staffSMTPSender = sendStaffSMTPWithTimeout

func sendStaffSMTPWithTimeout(host, port, user, pass, from string, to []string, msg []byte) error {
	conn, err := net.DialTimeout("tcp", host+":"+port, staffSMTPTimeout)
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(staffSMTPTimeout))
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp client: %w", err)
	}
	defer func() { _ = c.Close() }()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
	}
	if user != "" {
		if err := c.Auth(smtp.PlainAuth("", user, pass, host)); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := c.Mail(from); err != nil {
		return fmt.Errorf("smtp mail: %w", err)
	}
	for _, rcpt := range to {
		if err := c.Rcpt(rcpt); err != nil {
			return fmt.Errorf("smtp rcpt: %w", err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp close: %w", err)
	}
	return c.Quit()
}

// errInviteEmailSkipped marks the explicit fallback when the breaker is open.
var errInviteEmailSkipped = errors.New("invite email skipped: smtp circuit open")

// staffNotifierImpl — implementasi domain.StaffNotifier.
// Kirim email via SMTP + WA via integration-gateway.
type staffNotifierImpl struct {
	emailHost     string
	emailPort     string
	emailUser     string
	emailPass     string
	emailFrom     string
	waGatewayURL  string
	waInternalKey string
	httpClient    *http.Client
}

// NewStaffNotifier bikin notifier dari env.
// Env wajib: SMTP_HOST, SMTP_PORT, SMTP_USER, SMTP_PASS, SMTP_FROM,
// INTEGRATION_GATEWAY_URL, INTERNAL_API_KEY
func NewStaffNotifier() domain.StaffNotifier {
	return &staffNotifierImpl{
		emailHost:     os.Getenv("SMTP_HOST"),
		emailPort:     os.Getenv("SMTP_PORT"),
		emailUser:     os.Getenv("SMTP_USER"),
		emailPass:     os.Getenv("SMTP_PASS"),
		emailFrom:     os.Getenv("SMTP_FROM"),
		waGatewayURL:  os.Getenv("INTEGRATION_GATEWAY_URL"),
		waInternalKey: os.Getenv("INTERNAL_API_KEY"),
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// SendInviteEmail kirim token undangan via SMTP.
// Kalau SMTP tidak dikonfigurasi -> log ke stdout (dev mode) tapi return nil agar flow tidak terhenti.
func (n *staffNotifierImpl) SendInviteEmail(ctx context.Context, email, staffName, token, merchantName string) error {
	if n.emailHost == "" || n.emailPort == "" {
		log.Printf("[StaffInvite] EMAIL MOCK to=%s name=%s token=%s merchant=%s", email, staffName, token, merchantName)
		return nil
	}

	subject := fmt.Sprintf("Undangan Staff %s", merchantName)
	body := fmt.Sprintf(`Halo %s,

Kamu diundang jadi staff toko "%s".

Token undangan: %s

Gunakan token ini di aplikasi TEMBUS Merchant (menu Staff -> Terima Undangan) untuk mulai bekerja. Token berlaku 7 hari.

- Tim TEMBUS`, staffName, merchantName, token)

	if err := staffSMTPBreaker.Allow(); err != nil {
		return fmt.Errorf("%w: %v", errInviteEmailSkipped, err)
	}
	to := []string{email}
	msg := []byte("To: " + email + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"\r\n" + body + "\r\n")

	err := staffSMTPSender(n.emailHost, n.emailPort, n.emailUser, n.emailPass, n.emailFrom, to, msg)
	recordStaffSMTPOutcome(err)
	if err != nil {
		log.Printf("[StaffInvite] EMAIL FAILED to=%s err=%v", email, err)
		return fmt.Errorf("kirim email gagal: %w", err)
	}
	log.Printf("[StaffInvite] EMAIL SENT to=%s", email)
	return nil
}

// SendInviteWhatsApp kirim token undangan via integration-gateway.
func (n *staffNotifierImpl) SendInviteWhatsApp(ctx context.Context, phone, staffName, token, merchantName string) error {
	if n.waGatewayURL == "" || n.waInternalKey == "" {
		log.Printf("[StaffInvite] WA MOCK to=%s name=%s token=%s merchant=%s", phone, staffName, token, merchantName)
		return nil
	}

	// Format nomor WA: pastikan diawali 62 (Indonesia) tanpa +/0 di depan
	waTo := normalizeWA(phone)
	if waTo == "" {
		return fmt.Errorf("nomor WA tidak valid: %s", phone)
	}

	message := fmt.Sprintf(`Halo %s, kamu diundang jadi staff toko "%s".

Token: %s

Buka aplikasi TEMBUS Merchant -> Staff -> Terima Undangan.
Token berlaku 7 hari.

- Tim TEMBUS`, staffName, merchantName, token)

	payload := map[string]string{
		"to":      waTo,
		"message": message,
	}
	body, _ := json.Marshal(payload)

	url := n.waGatewayURL + "/api/internal/otp/send-wa"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("buat request WA: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Api-Key", n.waInternalKey)

	resp, err := n.httpClient.Do(req)
	if err != nil {
		log.Printf("[StaffInvite] WA HTTP ERROR to=%s err=%v", phone, err)
		return fmt.Errorf("kirim WA gagal: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		respBody, _ := io.ReadAll(resp.Body)
		log.Printf("[StaffInvite] WA NON-200 to=%s status=%d body=%s", phone, resp.StatusCode, string(respBody))
		return fmt.Errorf("WA gateway error status %d", resp.StatusCode)
	}

	log.Printf("[StaffInvite] WA SENT to=%s", phone)
	return nil
}

// normalizeWA bersihkan nomor ke format 62xxx (tanpa +/0 di depan).
func normalizeWA(phone string) string {
	// Hapus non-digit
	digits := ""
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			digits += string(r)
		}
	}
	// Hapus leading 0/+62
	if len(digits) > 0 && digits[0] == '0' {
		digits = "62" + digits[1:]
	} else if len(digits) > 2 && digits[:2] == "62" {
		// sudah benar
	} else if len(digits) > 0 {
		digits = "62" + digits
	}
	return digits
}
