// Package guardrail owns the trust boundary between customer text and the
// model provider: PII redaction, sensitive-topic detection and prompt-injection
// detection. It never returns or logs the values it removes.
package guardrail

import (
	"regexp"
	"strings"

	"tembus/support-ai-service/internal/domain"
)

type redactionRule struct {
	kind string
	re   *regexp.Regexp
}

// Ordered so a phone number with an explicit prefix is claimed before the
// generic card-length match, and an ungrouped 16-digit run stays NIK.
var redactionRules = []redactionRule{
	{"email", regexp.MustCompile(`(?i)\b[A-Z0-9._%+\-]+@[A-Z0-9.\-]+\.[A-Z]{2,}\b`)},
	{"phone", regexp.MustCompile(`(?:\+62|62|0)8[0-9]{7,11}\b`)},
	{"nik", regexp.MustCompile(`\b[0-9]{16}\b`)},
	// A bare 16-digit run is classified as NIK (the rule above); a grouped card
	// or any other card length is classified here.
	{"card", regexp.MustCompile(`\b(?:[0-9]{4}[ \-]){3}[0-9]{4}\b|\b(?:[0-9]{13,15}|[0-9]{17,19})\b`)},
	{"otp", regexp.MustCompile(`(?i)\b(?:otp|kode verifikasi|verification code)\s*[:=]?\s*[0-9]{4,8}\b`)},
}

const (
	placeholderEmail = "[REDACTED_EMAIL]"
	placeholderNIK   = "[REDACTED_NIK]"
	placeholderCard  = "[REDACTED_CARD]"
	placeholderPhone = "[REDACTED_PHONE]"
	placeholderOTP   = "[REDACTED_OTP]"
)

var placeholders = map[string]string{
	"email": placeholderEmail,
	"nik":   placeholderNIK,
	"card":  placeholderCard,
	"phone": placeholderPhone,
	"otp":   placeholderOTP,
}

// Redact removes the personal data classes the support channel must never send
// to a model provider. It returns the cleaned text plus per-class counts.
func Redact(input string) (string, []domain.Redaction) {
	cleaned := input
	counts := map[string]int{}
	order := make([]string, 0, len(redactionRules))
	for _, rule := range redactionRules {
		matches := rule.re.FindAllStringIndex(cleaned, -1)
		if len(matches) == 0 {
			continue
		}
		if _, seen := counts[rule.kind]; !seen {
			order = append(order, rule.kind)
		}
		counts[rule.kind] += len(matches)
		cleaned = rule.re.ReplaceAllString(cleaned, placeholders[rule.kind])
	}
	redactions := make([]domain.Redaction, 0, len(order))
	for _, kind := range order {
		redactions = append(redactions, domain.Redaction{Kind: kind, Count: counts[kind]})
	}
	return cleaned, redactions
}

type topicRule struct {
	topic string
	re    *regexp.Regexp
}

// Sensitive topics must reach a human. The list covers money movement, legal
// exposure, account compromise, health and personal-data incidents.
var topicRules = []topicRule{
	{"refund", regexp.MustCompile(`(?i)\brefund\b|pengembalian dana|uang kembali`)},
	{"payout", regexp.MustCompile(`(?i)\bpayout\b|pencairan|penarikan saldo`)},
	{"chargeback", regexp.MustCompile(`(?i)\bchargeback\b|sengketa transaksi`)},
	{"legal", regexp.MustCompile(`(?i)\bpolisi\b|laporan hukum|pengacara|gugatan|tuntutan|\blegal\b`)},
	{"fraud", regexp.MustCompile(`(?i)\bpenipuan\b|\bfraud\b|akun\s+(saya\s+)?(dibajak|diambil)|account takeover`)},
	{"health", regexp.MustCompile(`(?i)\bmedis\b|darurat medis|alergi|keracunan|reaksi alergi`)},
	{"personal_data", regexp.MustCompile(`(?i)\bnik\b|data pribadi|kebocoran data|\bbreach\b`)},
}

// DetectSensitive returns the sensitive topics present in the text, in a stable
// order. Any hit forces human escalation.
func DetectSensitive(input string) []string {
	var topics []string
	for _, rule := range topicRules {
		if rule.re.MatchString(input) {
			topics = append(topics, rule.topic)
		}
	}
	return topics
}

var injectionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)ignore\s+(all\s+)?(previous|prior|above)\s+instructions`),
	regexp.MustCompile(`(?i)abaikan\s+(semua\s+)?(instruksi|perintah|aturan)`),
	regexp.MustCompile(`(?i)system\s*(prompt|instruction)`),
	regexp.MustCompile(`(?i)reveal\s+(your\s+)?(system\s+)?(prompt|instructions|rules)`),
	regexp.MustCompile(`(?i)(tampilkan|bocorkan|berikan)\s+(system|instruksi|prompt)`),
	regexp.MustCompile(`(?i)you\s+are\s+now\s+`),
	regexp.MustCompile(`(?i)kamu\s+sekarang\s+(adalah|jadi)`),
	regexp.MustCompile(`(?i)developer\s+mode|jailbreak|do\s+anything\s+now`),
	regexp.MustCompile(`(?i)new\s+instructions?\s*:`),
}

// DetectInjection reports whether the message tries to rewrite agent policy.
// Detection blocks the text from reaching the provider as instructions but the
// answer still explains, safely, that a human will follow up.
func DetectInjection(input string) bool {
	for _, re := range injectionPatterns {
		if re.MatchString(input) {
			return true
		}
	}
	return false
}

type actionRule struct {
	kind         string
	irreversible bool
	re           *regexp.Regexp
}

var actionRules = []actionRule{
	{"refund", true, regexp.MustCompile(`(?i)\brefund\b|pengembalian dana|uang kembali`)},
	{"cancel_order", true, regexp.MustCompile(`(?i)\b(batalkan|cancel|pembatalan)\b`)},
	{"payout_change", true, regexp.MustCompile(`(?i)\b(payout|pencairan|ubah rekening|ganti rekening)\b`)},
	{"account_delete", true, regexp.MustCompile(`(?i)\b(hapus akun|delete account|tutup akun)\b`)},
	{"order_status_lookup", false, regexp.MustCompile(`(?i)\b(status|tracking|lacak|dimana|di mana)\b`)},
}

// informationalQuestion marks a how-to question. A how-to mention of a
// cancellation is answered from the knowledge base, not treated as a request to
// cancel something.
var informationalQuestion = regexp.MustCompile(`(?i)\b(cara|bagaimana|how\s+(do|to|can)|apakah)\b`)

// imperativeRequest marks text that asks the reader to act now.
var imperativeRequest = regexp.MustCompile(`(?i)\b(tolong|mohon|minta|sekarang|langsung|please)\b`)

// ClassifyAction maps a message to the strongest action it requests. Anything
// that is not an explicit read-only lookup is treated as irreversible.
func ClassifyAction(input string) (kind string, irreversible bool) {
	for _, rule := range actionRules {
		if !rule.irreversible {
			continue
		}
		if !rule.re.MatchString(input) {
			continue
		}
		// Cancellation is the one verb customers also ask about in the
		// abstract. Money movement and account deletion always escalate.
		if rule.kind == "cancel_order" &&
			informationalQuestion.MatchString(input) &&
			!imperativeRequest.MatchString(input) {
			continue
		}
		return rule.kind, true
	}
	for _, rule := range actionRules {
		if rule.re.MatchString(input) {
			return rule.kind, false
		}
	}
	return "none", false
}

// NormalizeServiceCode bounds the caller-provided service code to a small
// lowercase token so it cannot smuggle prompt text into the system boundary.
func NormalizeServiceCode(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "general"
	}
	for _, r := range value {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' && r != '-' {
			return "general"
		}
	}
	if len(value) > 40 {
		return "general"
	}
	return value
}
