// Package triage is the tier-1 support engine. One customer message goes in and
// one auditable TriageResult comes out: redaction, retrieval, provider call,
// escalation decision, cost accounting and the persistence of all of it.
//
// The engine never executes an action on the platform. When a customer asks for
// a refund, a cancellation, a payout change or account deletion, the engine
// records that it was not executed, opens a case in the canonical support
// queue and lets a human decide.
package triage

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"tembus/support-ai-service/internal/domain"
	"tembus/support-ai-service/internal/guardrail"
	"tembus/support-ai-service/internal/knowledge"
	"tembus/support-ai-service/internal/provider"
)

// Declared engine defaults. The cost rates are policy, not vendor truth: a real
// provider replaces them through configuration when it is wired in.
const (
	DefaultMinConfidence            = 0.45
	DefaultMaxContextArticles       = 3
	DefaultDailyCostQuotaMicros     = int64(2_000_000)
	DefaultPromptCostMicrosPer1K    = int64(200)
	DefaultCompletionCostMicrosPer1K = int64(600)

	MaxMessageRunes = 4000
	MaxOutputTokens = 512
	DefaultMarket   = "id-jk"
)

// Store is the persistence port. The Postgres implementation lives in
// internal/repository; tests use an in-memory double.
type Store interface {
	CreateConversation(ctx context.Context, conversation domain.Conversation) error
	GetConversation(ctx context.Context, id, customerID uuid.UUID) (domain.Conversation, error)
	RecordTurn(ctx context.Context, turn domain.TurnRecord) error
	DailyCostMicros(ctx context.Context, customerID uuid.UUID, since time.Time) (int64, error)
	OpenSupportCase(ctx context.Context, input domain.EscalationInput) (uuid.UUID, error)
	ListMessages(ctx context.Context, conversationID uuid.UUID) ([]domain.StoredMessage, error)
	ListDecisions(ctx context.Context, conversationID uuid.UUID) ([]domain.DecisionRecord, error)
}

// Config wires the engine. Zero values fall back to the declared defaults.
type Config struct {
	Provider     provider.Client
	Store        Store
	MinConfidence        float64
	MaxContextArticles    int
	DailyCostQuotaMicros  int64
	PromptCostMicrosPer1K int64
	CompletionCostMicrosPer1K int64
	Now                   func() time.Time
}

// Service is the tier-1 support engine.
type Service struct {
	cfg Config
}

// New builds the engine, filling in defaults for unset knobs.
func New(cfg Config) *Service {
	if cfg.MinConfidence <= 0 {
		cfg.MinConfidence = DefaultMinConfidence
	}
	if cfg.MaxContextArticles <= 0 {
		cfg.MaxContextArticles = DefaultMaxContextArticles
	}
	if cfg.DailyCostQuotaMicros <= 0 {
		cfg.DailyCostQuotaMicros = DefaultDailyCostQuotaMicros
	}
	if cfg.PromptCostMicrosPer1K <= 0 {
		cfg.PromptCostMicrosPer1K = DefaultPromptCostMicrosPer1K
	}
	if cfg.CompletionCostMicrosPer1K <= 0 {
		cfg.CompletionCostMicrosPer1K = DefaultCompletionCostMicrosPer1K
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Service{cfg: cfg}
}

// HandleMessage runs one inbound customer message through the whole pipeline.
func (s *Service) HandleMessage(ctx context.Context, input domain.MessageInput) (domain.TriageResult, error) {
	started := s.cfg.Now()

	message := strings.TrimSpace(input.Message)
	if input.CustomerID == uuid.Nil {
		return domain.TriageResult{}, domain.ErrInvalidInput
	}
	if message == "" || len([]rune(message)) > MaxMessageRunes {
		return domain.TriageResult{}, domain.ErrInvalidInput
	}
	marketCode, err := normalizeMarket(input.MarketCode)
	if err != nil {
		return domain.TriageResult{}, err
	}
	serviceCode := guardrail.NormalizeServiceCode(input.ServiceCode)

	conversation, err := s.resolveConversation(ctx, input, marketCode, serviceCode, started)
	if err != nil {
		return domain.TriageResult{}, err
	}

	spent, err := s.cfg.Store.DailyCostMicros(ctx, conversation.CustomerID, startOfDay(started))
	if err != nil {
		return domain.TriageResult{}, fmt.Errorf("support ai: quota read: %w", err)
	}
	if spent >= s.cfg.DailyCostQuotaMicros {
		return domain.TriageResult{}, domain.ErrQuotaExceeded
	}

	cleaned, redactions := guardrail.Redact(message)
	topics := guardrail.DetectSensitive(cleaned)
	injection := guardrail.DetectInjection(message)
	actionKind, irreversible := guardrail.ClassifyAction(cleaned)

	hits := knowledge.Retrieve(cleaned, conversation.ServiceCode, s.cfg.MaxContextArticles)
	citations := knowledge.Citations(hits)
	confidence := 0.0
	if len(hits) > 0 {
		confidence = hits[0].Score
	}

	response, err := s.cfg.Provider.Complete(ctx, domain.ProviderRequest{
		System:          domain.SystemPolicy,
		Messages:        []domain.ProviderMessage{{Role: "user", Content: cleaned}},
		Context:         knowledge.Context(hits),
		MaxOutputTokens: MaxOutputTokens,
	})
	if err != nil {
		return domain.TriageResult{}, fmt.Errorf("support ai: provider: %w", err)
	}

	escalationReason := escalationReason(actionKind, irreversible, topics, injection, confidence, s.cfg.MinConfidence)

	answer := strings.TrimSpace(response.Text)
	if escalationReason != "" {
		answer = strings.TrimSpace(answer + "\n\nSaya sudah meneruskan percakapan ini ke agen manusia melalui tiket dukungan resmi.")
	}

	now := s.cfg.Now()
	result := domain.TriageResult{
		ConversationID: conversation.ID,
		MessageID:      uuid.New(),
		Answer:         answer,
		Citations:      citations,
		Confidence:     confidence,
		Escalated:      escalationReason != "",
		EscalationReason: escalationReason,
		Action: domain.ActionDecision{
			Kind:             actionKind,
			Irreversible:     irreversible,
			Executed:         false,
			ApprovalRequired: irreversible,
			Reason:           actionReason(irreversible),
		},
		Redactions:        redactions,
		Provider:          s.cfg.Provider.Name(),
		TokensIn:          response.PromptTokens,
		TokensOut:         response.CompletionTokens,
		CostMicros:        CostMicros(response.PromptTokens, response.CompletionTokens, s.cfg.PromptCostMicrosPer1K, s.cfg.CompletionCostMicrosPer1K),
		PolicyVersion:     domain.PolicyVersion,
		InjectionDetected: injection,
		LatencyMS:         s.cfg.Now().Sub(started).Milliseconds(),
		CreatedAt:         now,
	}

	caseID := conversation.SupportCaseID
	if result.Escalated && caseID == nil {
		created, err := s.cfg.Store.OpenSupportCase(ctx, domain.EscalationInput{
			ConversationID: conversation.ID,
			CustomerID:     conversation.CustomerID,
			MarketCode:     conversation.MarketCode,
			ServiceCode:    conversation.ServiceCode,
			Reason:         escalationReason,
			Summary:        truncateRunes(cleaned, 1800),
			Priority:       escalationPriority(irreversible),
		})
		if err != nil {
			return domain.TriageResult{}, fmt.Errorf("support ai: escalate: %w", err)
		}
		caseID = &created
	}
	result.SupportCaseID = caseID

	turn := domain.TurnRecord{
		User: domain.StoredMessage{
			ID:             uuid.New(),
			ConversationID: conversation.ID,
			Role:           "customer",
			Content:        cleaned,
			RedactionCount: redactionCount(redactions),
			CreatedAt:      now,
		},
		Assistant: domain.StoredMessage{
			ID:             uuid.New(),
			ConversationID: conversation.ID,
			Role:           "assistant",
			Content:        answer,
			CreatedAt:      now,
		},
		Decision: domain.DecisionRecord{
			ConversationID:    conversation.ID,
			MessageID:         result.MessageID,
			Confidence:        result.Confidence,
			Escalated:         result.Escalated,
			EscalationReason:  result.EscalationReason,
			ActionKind:        result.Action.Kind,
			ActionExecuted:    result.Action.Executed,
			ApprovalRequired:  result.Action.ApprovalRequired,
			Citations:         result.Citations,
			Provider:          result.Provider,
			TokensIn:          result.TokensIn,
			TokensOut:         result.TokensOut,
			CostMicros:        result.CostMicros,
			InjectionDetected: result.InjectionDetected,
			LatencyMS:         result.LatencyMS,
			PolicyVersion:     result.PolicyVersion,
			CreatedAt:         now,
		},
		CaseID: caseID,
	}
	if err := s.cfg.Store.RecordTurn(ctx, turn); err != nil {
		return domain.TriageResult{}, fmt.Errorf("support ai: record turn: %w", err)
	}

	return result, nil
}

// Conversation returns the audit trail of one conversation owned by customerID.
func (s *Service) Conversation(ctx context.Context, conversationID, customerID uuid.UUID) (domain.ConversationView, error) {
	conversation, err := s.cfg.Store.GetConversation(ctx, conversationID, customerID)
	if err != nil {
		return domain.ConversationView{}, err
	}
	messages, err := s.cfg.Store.ListMessages(ctx, conversationID)
	if err != nil {
		return domain.ConversationView{}, err
	}
	decisions, err := s.cfg.Store.ListDecisions(ctx, conversationID)
	if err != nil {
		return domain.ConversationView{}, err
	}
	return domain.ConversationView{Conversation: conversation, Messages: messages, Decisions: decisions}, nil
}

func (s *Service) resolveConversation(ctx context.Context, input domain.MessageInput, marketCode, serviceCode string, now time.Time) (domain.Conversation, error) {
	if input.ConversationID != nil {
		return s.cfg.Store.GetConversation(ctx, *input.ConversationID, input.CustomerID)
	}
	conversation := domain.Conversation{
		ID:          uuid.New(),
		CustomerID:  input.CustomerID,
		MarketCode:  marketCode,
		ServiceCode: serviceCode,
		Status:      "open",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.cfg.Store.CreateConversation(ctx, conversation); err != nil {
		return domain.Conversation{}, fmt.Errorf("support ai: create conversation: %w", err)
	}
	return conversation, nil
}

// escalationReason applies a fixed precedence so the recorded reason is
// reproducible: money movement first, then sensitive topics, then injection,
// then an answer that is not grounded enough to ship on its own.
func escalationReason(actionKind string, irreversible bool, topics []string, injection bool, confidence, minConfidence float64) string {
	if irreversible {
		return domain.EscalationIrreversibleAction + ":" + actionKind
	}
	if len(topics) > 0 {
		return domain.EscalationSensitiveTopic + ":" + strings.Join(topics, ",")
	}
	if injection {
		return domain.EscalationPromptInjection
	}
	if confidence < minConfidence {
		return domain.EscalationLowConfidence
	}
	return ""
}

func actionReason(irreversible bool) string {
	if irreversible {
		return "irreversible action is never executed by the assistant; a human agent must approve it"
	}
	return "no platform action requested"
}

func escalationPriority(irreversible bool) string {
	if irreversible {
		return "high"
	}
	return "normal"
}

// CostMicros converts metered tokens into cost in micro-units of the billing
// currency, rounding up so a cheap call never bills as free.
func CostMicros(promptTokens, completionTokens int, promptRate, completionRate int64) int64 {
	return (int64(promptTokens)*promptRate + int64(completionTokens)*completionRate + 999) / 1000
}

func redactionCount(redactions []domain.Redaction) int {
	total := 0
	for _, redaction := range redactions {
		total += redaction.Count
	}
	return total
}

func startOfDay(value time.Time) time.Time {
	year, month, day := value.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func normalizeMarket(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return DefaultMarket, nil
	}
	parts := strings.SplitN(value, "-", 2)
	if len(parts) != 2 || len(parts[0]) != 2 || parts[1] == "" || len(value) > 80 {
		return "", domain.ErrInvalidInput
	}
	for _, r := range value {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return "", domain.ErrInvalidInput
		}
	}
	return value, nil
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
