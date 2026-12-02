// Package provider is the model boundary. The support pipeline never talks to a
// vendor SDK directly: it hands an already-redacted ProviderRequest to a Client.
// The default client is deterministic and local, so the service keeps working
// with no credentials and tests stay reproducible.
package provider

import (
	"context"
	"strings"

	"tembus/support-ai-service/internal/domain"
)

// Client is the single seam a real model provider plugs into.
type Client interface {
	Name() string
	Complete(ctx context.Context, req domain.ProviderRequest) (domain.ProviderResponse, error)
}

// Local answers from the supplied knowledge base context only. It cannot invent
// policy because it has no other source of text, and it never echoes customer
// input, which is what makes it safe against instruction-following requests.
type Local struct{}

// NewLocal returns the deterministic local client.
func NewLocal() Local { return Local{} }

// Name identifies the client in the audit record.
func (Local) Name() string { return "local-deterministic" }

// Complete composes a tier-1 answer from the KnowledgeBase context.
func (Local) Complete(ctx context.Context, req domain.ProviderRequest) (domain.ProviderResponse, error) {
	if err := ctx.Err(); err != nil {
		return domain.ProviderResponse{}, err
	}

	var answer strings.Builder
	if len(req.Context) == 0 {
		answer.WriteString("Saya belum menemukan panduan yang cocok untuk pertanyaan ini. Saya sambungkan ke agen manusia melalui tiket dukungan.")
	} else {
		answer.WriteString("Berdasarkan basis pengetahuan TEMBUS:\n")
		for index, article := range req.Context {
			if index >= 2 {
				break
			}
			answer.WriteString("- ")
			answer.WriteString(article.Body)
			answer.WriteString(" [")
			answer.WriteString(article.ArticleID)
			answer.WriteString("]\n")
		}
		answer.WriteString("Jika ini belum menjawab, balas dan saya teruskan ke agen manusia.")
	}

	text := answer.String()
	return domain.ProviderResponse{
		Text:             text,
		PromptTokens:     EstimateTokens(promptSurface(req)),
		CompletionTokens: EstimateTokens(text),
	}, nil
}

// promptSurface is the text the local client actually reads, used for the token
// count. It is built from the same fields a remote client would bill.
func promptSurface(req domain.ProviderRequest) string {
	var surface strings.Builder
	surface.WriteString(req.System)
	for _, message := range req.Messages {
		surface.WriteString(message.Content)
	}
	for _, article := range req.Context {
		surface.WriteString(article.Title)
		surface.WriteString(article.Body)
	}
	return surface.String()
}

// EstimateTokens is a fixed 4-characters-per-token approximation. It exists so
// cost is metered deterministically without a tokenizer dependency; a remote
// client reports real usage instead.
func EstimateTokens(value string) int {
	if value == "" {
		return 0
	}
	return (len([]rune(value)) + 3) / 4
}
