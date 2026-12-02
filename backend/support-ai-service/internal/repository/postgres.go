// Package repository is the Postgres implementation of the triage Store port.
//
// Escalation is written into the canonical support_cases queue owned by
// admin-service: the assistant never owns a second ticket store, it only opens
// a case and records why.
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"tembus/support-ai-service/internal/domain"
)

// PostgresStore implements triage.Store.
type PostgresStore struct {
	db *sql.DB
}

// NewPostgresStore wraps an existing pool. The caller owns the pool.
func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

// CreateConversation inserts the audit header for a new thread.
func (s *PostgresStore) CreateConversation(ctx context.Context, conversation domain.Conversation) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO support_ai_conversations
			(id, customer_id, market_code, service_code, status, support_case_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		conversation.ID,
		conversation.CustomerID,
		conversation.MarketCode,
		conversation.ServiceCode,
		conversation.Status,
		conversation.SupportCaseID,
		conversation.CreatedAt,
		conversation.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert conversation: %w", err)
	}
	return nil
}

// GetConversation scopes the read to the caller so one customer can never read
// another customer's thread.
func (s *PostgresStore) GetConversation(ctx context.Context, id, customerID uuid.UUID) (domain.Conversation, error) {
	var conversation domain.Conversation
	err := s.db.QueryRowContext(ctx, `
		SELECT id, customer_id, market_code, service_code, status, support_case_id, created_at, updated_at
		FROM support_ai_conversations
		WHERE id = $1 AND customer_id = $2`,
		id, customerID,
	).Scan(
		&conversation.ID,
		&conversation.CustomerID,
		&conversation.MarketCode,
		&conversation.ServiceCode,
		&conversation.Status,
		&conversation.SupportCaseID,
		&conversation.CreatedAt,
		&conversation.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Conversation{}, domain.ErrConversationNotFound
	}
	if err != nil {
		return domain.Conversation{}, fmt.Errorf("select conversation: %w", err)
	}
	return conversation, nil
}

// RecordTurn writes the customer message, the answer, the decision and the
// conversation state change in one transaction so an audit trail never has a
// decision without its answer.
func (s *PostgresStore) RecordTurn(ctx context.Context, turn domain.TurnRecord) error {
	citations, err := json.Marshal(nonNilCitations(turn.Decision.Citations))
	if err != nil {
		return fmt.Errorf("encode citations: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin turn: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO support_ai_messages (id, conversation_id, role, content, redaction_count, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		turn.User.ID, turn.User.ConversationID, turn.User.Role, turn.User.Content, turn.User.RedactionCount, turn.User.CreatedAt,
	); err != nil {
		return fmt.Errorf("insert customer message: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO support_ai_messages (id, conversation_id, role, content, redaction_count, created_at)
		VALUES ($1, $2, $3, $4, 0, $5)`,
		turn.Assistant.ID, turn.Assistant.ConversationID, turn.Assistant.Role, turn.Assistant.Content, turn.Assistant.CreatedAt,
	); err != nil {
		return fmt.Errorf("insert assistant message: %w", err)
	}

	decision := turn.Decision
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO support_ai_decisions
			(conversation_id, message_id, confidence, escalated, escalation_reason, action_kind,
			 action_executed, approval_required, citations, provider, tokens_in, tokens_out,
			 cost_micros, injection_detected, latency_ms, policy_version, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11, $12, $13, $14, $15, $16, $17)`,
		decision.ConversationID, decision.MessageID, decision.Confidence, decision.Escalated,
		decision.EscalationReason, decision.ActionKind, decision.ActionExecuted, decision.ApprovalRequired,
		string(citations), decision.Provider, decision.TokensIn, decision.TokensOut, decision.CostMicros,
		decision.InjectionDetected, decision.LatencyMS, decision.PolicyVersion, decision.CreatedAt,
	); err != nil {
		return fmt.Errorf("insert decision: %w", err)
	}

	status := "open"
	if turn.CaseID != nil {
		status = "escalated"
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE support_ai_conversations
		SET status = $2,
		    support_case_id = COALESCE(support_case_id, $3),
		    updated_at = $4
		WHERE id = $1`,
		decision.ConversationID, status, turn.CaseID, decision.CreatedAt,
	); err != nil {
		return fmt.Errorf("update conversation: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit turn: %w", err)
	}
	return nil
}

// DailyCostMicros sums the recorded cost facts for one customer since `since`.
func (s *PostgresStore) DailyCostMicros(ctx context.Context, customerID uuid.UUID, since time.Time) (int64, error) {
	var total int64
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(d.cost_micros), 0)
		FROM support_ai_decisions d
		JOIN support_ai_conversations c ON c.id = d.conversation_id
		WHERE c.customer_id = $1 AND d.created_at >= $2`,
		customerID, since,
	).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("sum daily cost: %w", err)
	}
	return total, nil
}

// OpenSupportCase creates a case in the canonical support queue and records the
// assistant handoff as the first event. Both writes share one transaction so a
// case never exists without the reason it was opened.
func (s *PostgresStore) OpenSupportCase(ctx context.Context, input domain.EscalationInput) (uuid.UUID, error) {
	subject := strings.TrimSpace(input.Summary)
	if subject == "" {
		subject = "Support AI escalation"
	}
	subject = truncate(subject, 180)

	description := fmt.Sprintf("Support AI escalation (%s).\n\n%s", input.Reason, input.Summary)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return uuid.Nil, fmt.Errorf("begin case: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var caseID uuid.UUID
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO support_cases
			(requester_id, requester_role, category, subject, description,
			 service_code, market_code, priority)
		VALUES ($1, 'customer', $2, $3, $4, $5, $6, $7)
		RETURNING id`,
		input.CustomerID,
		categoryFor(input.Reason),
		subject,
		description,
		input.ServiceCode,
		input.MarketCode,
		casePriority(input.Priority),
	).Scan(&caseID); err != nil {
		return uuid.Nil, fmt.Errorf("insert support case: %w", err)
	}

	metadata, err := json.Marshal(map[string]any{
		"source":          "support_ai",
		"conversation_id": input.ConversationID.String(),
		"reason":          input.Reason,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("encode event metadata: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO support_case_events (case_id, event_type, actor_role, note, metadata)
		VALUES ($1, 'ai_escalated', 'support_ai', $2, $3::jsonb)`,
		caseID, input.Reason, string(metadata),
	); err != nil {
		return uuid.Nil, fmt.Errorf("insert case event: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return uuid.Nil, fmt.Errorf("commit case: %w", err)
	}
	return caseID, nil
}

// ListMessages returns the stored (already redacted) thread in order.
func (s *PostgresStore) ListMessages(ctx context.Context, conversationID uuid.UUID) ([]domain.StoredMessage, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, conversation_id, role, content, redaction_count, created_at
		FROM support_ai_messages
		WHERE conversation_id = $1
		ORDER BY created_at ASC, id ASC`,
		conversationID,
	)
	if err != nil {
		return nil, fmt.Errorf("select messages: %w", err)
	}
	defer func() { _ = rows.Close() }()

	messages := make([]domain.StoredMessage, 0, 8)
	for rows.Next() {
		var message domain.StoredMessage
		if err := rows.Scan(
			&message.ID,
			&message.ConversationID,
			&message.Role,
			&message.Content,
			&message.RedactionCount,
			&message.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate messages: %w", err)
	}
	return messages, nil
}

// ListDecisions returns the evaluation trail of one conversation.
func (s *PostgresStore) ListDecisions(ctx context.Context, conversationID uuid.UUID) ([]domain.DecisionRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT conversation_id, message_id, confidence, escalated, escalation_reason, action_kind,
		       action_executed, approval_required, citations, provider, tokens_in, tokens_out,
		       cost_micros, injection_detected, latency_ms, policy_version, created_at
		FROM support_ai_decisions
		WHERE conversation_id = $1
		ORDER BY created_at ASC`,
		conversationID,
	)
	if err != nil {
		return nil, fmt.Errorf("select decisions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	decisions := make([]domain.DecisionRecord, 0, 8)
	for rows.Next() {
		var decision domain.DecisionRecord
		var citations []byte
		if err := rows.Scan(
			&decision.ConversationID,
			&decision.MessageID,
			&decision.Confidence,
			&decision.Escalated,
			&decision.EscalationReason,
			&decision.ActionKind,
			&decision.ActionExecuted,
			&decision.ApprovalRequired,
			&citations,
			&decision.Provider,
			&decision.TokensIn,
			&decision.TokensOut,
			&decision.CostMicros,
			&decision.InjectionDetected,
			&decision.LatencyMS,
			&decision.PolicyVersion,
			&decision.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan decision: %w", err)
		}
		if len(citations) > 0 {
			if err := json.Unmarshal(citations, &decision.Citations); err != nil {
				return nil, fmt.Errorf("decode citations: %w", err)
			}
		}
		decisions = append(decisions, decision)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate decisions: %w", err)
	}
	return decisions, nil
}

// categoryFor keeps the canonical case category bounded and stable so the
// admin queue can filter on it.
func categoryFor(reason string) string {
	switch {
	case strings.HasPrefix(reason, domain.EscalationIrreversibleAction):
		return "support_ai_irreversible_action"
	case strings.HasPrefix(reason, domain.EscalationSensitiveTopic):
		return "support_ai_sensitive_topic"
	case strings.HasPrefix(reason, domain.EscalationPromptInjection):
		return "support_ai_prompt_injection"
	default:
		return "support_ai_low_confidence"
	}
}

func casePriority(value string) string {
	switch value {
	case "low", "normal", "high", "urgent":
		return value
	default:
		return "normal"
	}
}

func nonNilCitations(citations []domain.Citation) []domain.Citation {
	if citations == nil {
		return []domain.Citation{}
	}
	return citations
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
