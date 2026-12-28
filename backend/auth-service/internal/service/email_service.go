package service

import (
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/smtp"
	"os"
	"time"

	"tembus/pkg/resilience"
)

const smtpTimeout = 10 * time.Second

type EmailService interface {
	SendPasswordResetOTP(email, code string) error
	SendGenericNotification(email, recipientName, subject, body string) error
}

// smtpSender is the seam that lets tests prove the breaker gates outbound
// SMTP without a live mail server.
type smtpSender func(host, port, user, pass, from string, to []string, msg []byte) error

var smtpBreaker = resilience.NewCircuitBreaker(resilience.BreakerOptions{
	Name:             "smtp_email",
	FailureThreshold: 5,
	SuccessThreshold: 2,
	OpenTimeout:      30 * time.Second,
})

func recordSMTPOutcome(err error) {
	if err != nil {
		smtpBreaker.RecordFailure()
	} else {
		smtpBreaker.RecordSuccess()
	}
	if smtpBreaker.State() == "open" {
		slog.Warn("provider_circuit_open", "provider", "smtp", "breaker", smtpBreaker.Name(), "state", smtpBreaker.State())
	}
}

type smtpEmailService struct {
	host     string
	port     string
	user     string
	pass     string
	fromAddr string
	send     smtpSender
}

func NewEmailService() EmailService {
	host := os.Getenv("SMTP_HOST")
	port := os.Getenv("SMTP_PORT")
	user := os.Getenv("SMTP_USER")
	pass := os.Getenv("SMTP_PASS")
	fromAddr := os.Getenv("SMTP_FROM")

	if fromAddr == "" {
		fromAddr = "noreply@tembus.id"
	}

	return &smtpEmailService{
		host:     host,
		port:     port,
		user:     user,
		pass:     pass,
		fromAddr: fromAddr,
		send:     sendSMTPWithTimeout,
	}
}

// sendMail is the single exit to SMTP. An open breaker skips the outbound call
// and returns an explicit error; callers already treat email failures as
// non-fatal and surface them.
func (s *smtpEmailService) sendMail(to []string, msg []byte) error {
	if err := smtpBreaker.Allow(); err != nil {
		return fmt.Errorf("smtp circuit open, email skipped: %w", err)
	}
	sender := s.send
	if sender == nil {
		sender = sendSMTPWithTimeout
	}
	err := sender(s.host, s.port, s.user, s.pass, s.fromAddr, to, msg)
	recordSMTPOutcome(err)
	return err
}

// sendSMTPWithTimeout replaces smtp.SendMail, which dials with no timeout.
// net.DialTimeout + smtp.Client keeps the STARTTLS/Auth/Mail/Rcpt/Data flow
// while guaranteeing a bounded wall-clock for a stuck mail server.
func sendSMTPWithTimeout(host, port, user, pass, from string, to []string, msg []byte) error {
	conn, err := net.DialTimeout("tcp", host+":"+port, smtpTimeout)
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(smtpTimeout))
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
		auth := smtp.PlainAuth("", user, pass, host)
		if err := c.Auth(auth); err != nil {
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

func (s *smtpEmailService) SendPasswordResetOTP(email, code string) error {
	// Fallback to console if SMTP is not configured
	if s.host == "" || s.port == "" {
		fmt.Printf("{\"event\":\"email_otp_issued\",\"recipient\":\"%s\",\"code\":\"%s\",\"message\":\"MOCKED_EMAIL_NO_SMTP_CONFIG\"}\n", email, code)
		return nil
	}

	to := []string{email}
	subject := "Reset Password - TEMBUS Mitra Kurir"
	body := fmt.Sprintf("Kode OTP untuk reset password Anda adalah: %s\n\nKode ini berlaku selama 5 menit.\nJangan berikan kode ini kepada siapapun.", code)

	msg := []byte("To: " + email + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"\r\n" + body + "\r\n")

	if err := s.sendMail(to, msg); err != nil {
		fmt.Printf("{\"event\":\"email_otp_failed\",\"recipient\":\"%s\",\"error\":\"%s\"}\n", email, err.Error())
		return err
	}

	fmt.Printf("{\"event\":\"email_otp_sent\",\"recipient\":\"%s\"}\n", email)
	return nil
}

func (s *smtpEmailService) SendGenericNotification(email, recipientName, subject, body string) error {
	if s.host == "" || s.port == "" {
		fmt.Printf("{\"event\":\"email_notification_mocked\",\"recipient\":\"%s\",\"subject\":\"%s\"}\n", email, subject)
		return nil
	}

	to := []string{email}
	fullBody := fmt.Sprintf("Halo %s,\n\n%s\n\n— Tim TEMBUS", recipientName, body)
	msg := []byte("To: " + email + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"\r\n" + fullBody + "\r\n")

	if err := s.sendMail(to, msg); err != nil {
		fmt.Printf("{\"event\":\"email_notification_failed\",\"recipient\":\"%s\",\"error\":\"%s\"}\n", email, err.Error())
		return err
	}

	fmt.Printf("{\"event\":\"email_notification_sent\",\"recipient\":\"%s\",\"subject\":\"%s\"}\n", email, subject)
	return nil
}
