package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// settlementPayoutPending reports whether the gateway answered 2xx with a
// pending payout. Treating it as completed would post the release ledger and
// notify the merchant before the money settles; treating it as failed would
// requeue and risk a second transfer.
func settlementPayoutPending(resp *http.Response) bool {
	if resp == nil || resp.Body == nil {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return true
	}
	var out struct {
		Status string `json:"status"`
	}
	if len(body) == 0 || json.Unmarshal(body, &out) != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(out.Status), "pending")
}

func (s *merchantSettlementService) postSettlementReleaseJournal(ctx context.Context, settlement *domain.MerchantSettlement, disbRef string) {
	if s.ledgerRepo == nil {
		return
	}
	journal := &domain.LedgerJournal{
		ID:            uuid.New(),
		JournalType:   "SETTLEMENT",
		ReferenceType: "MERCHANT_SETTLEMENT_RELEASED",
		ReferenceID:   settlement.ID.String(),
		Reason:        fmt.Sprintf("Merchant Settlement Released for ID %s (Ref: %s)", settlement.ID.String(), disbRef),
		CreatedBy:     "SYSTEM",
		ActorRole:     "SYSTEM",
		CreatedAt:     time.Now(),
	}
	entries := []domain.LedgerEntry{
		{AccountName: "2102 - Merchant Compensation Payable", DebitIDR: settlement.NetPayoutIDR, CreditIDR: 0},
		{AccountName: "1101 - Cash / Bank", DebitIDR: 0, CreditIDR: settlement.NetPayoutIDR},
	}
	if _, err := s.ledgerRepo.CreateJournalReturningID(ctx, journal, entries); err != nil {
		slog.WarnContext(ctx, "merchant_settlement: failed to post ledger journal for release", "error", err)
	}
}
