package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"tembus/search-service/internal/domain"
)

// Declarations for this task's checklist. They are fixed before measuring:
// top-3 precision on the query set below, and a p95 latency ceiling.
const (
	precisionK               = 3
	declaredHybridPrecision  = 0.60
	searchLatencyTargetP95   = 250 * time.Millisecond
	latencySampleIterations  = 5
	personalizationUserA     = "f567a612-8272-4c04-b42b-8f1f80817018"
	personalizationUserB     = "8e7a2e6a-1e4a-4b31-8af7-202608080003"
	personalizationUserEmpty = "00000000-0000-4000-8000-000000000000"
)

// fixedQuerySet is the stable relevance corpus for this task: real Indonesian
// queries over the seeded catalog, mixing typos and spelling variants with the
// titles a shopper would accept as relevant.
var fixedQuerySet = []struct {
	query    string
	relevant []string
}{
	{query: "nasi gorengg", relevant: []string{"Nasi Goreng Spesial", "Nasi Goreng Level"}},
	{query: "sotto ayam", relevant: []string{"Soto Ayam Kampung", "Soto Ayam Siti E2E"}},
	{query: "pisang goring", relevant: []string{"Pisang Goreng"}},
	{query: "ayam goreng krispy", relevant: []string{"Ayam Goreng Krispi"}},
	{query: "bakso", relevant: []string{"Bakso UAT Full"}},
	{query: "es teh", relevant: []string{"Es Teh Manis"}},
	{query: "soto ayam", relevant: []string{"Soto Ayam Kampung", "Soto Ayam Siti E2E"}},
}

// liveRepository connects to the compose database through pgbouncer's session
// pool (the same one search-service uses in production). Unit-only runs skip;
// a DSN that is set but unreachable is a failure, not a skip.
//   SEARCH_TEST_DSN=postgres://postgres:1234@127.0.0.1:6432/tembus_session?sslmode=disable
func liveRepository(t *testing.T) *Repository {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("SEARCH_TEST_DSN"))
	if dsn == "" {
		t.Skip("set SEARCH_TEST_DSN (tembus_session) to run the live retrieval proof against the compose database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open live database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Ping(); err != nil {
		t.Fatalf("live database unreachable: %v", err)
	}
	return New(db)
}

func relevantTitles(titles []string, relevant []string) int {
	hits := 0
	for _, title := range titles {
		for _, want := range relevant {
			if title == want {
				hits++
				break
			}
		}
	}
	return hits
}

// precisionAtK divides by the retrieved list capped at k, not by k itself: the
// seeded catalog is smaller than k for narrow queries, so dividing by k would
// score corpus size instead of ranking quality. Nothing retrieved scores 0.
func precisionAtK(items []domain.Document, relevant []string) float64 {
	returned := len(items)
	if returned > precisionK {
		returned = precisionK
	}
	if returned == 0 {
		return 0
	}
	hits := relevantTitles(documentTitles(items[:returned]), relevant)
	return float64(hits) / float64(returned)
}

func documentTitles(items []domain.Document) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Title)
	}
	return out
}

func searchQuery(text string) (domain.Query, domain.Intent) {
	q := domain.Query{Text: text, MarketCode: "id-jk", Locale: "id-ID", Limit: 20}
	return q, domain.Understand(text, q.Locale)
}

// TestHybridRetrievalHandlesIndonesianSpellingVariants proves checklist item 3:
// typo and spelling variants return the relevant catalog entries.
func TestHybridRetrievalHandlesIndonesianSpellingVariants(t *testing.T) {
	repo := liveRepository(t)
	ctx := context.Background()
	for _, tc := range fixedQuerySet {
		t.Run(tc.query, func(t *testing.T) {
			q, intent := searchQuery(tc.query)
			items, err := repo.searchHybrid(ctx, q, intent, q.MarketCode, q.Locale, precisionK, 0)
			if err != nil {
				t.Fatalf("hybrid retrieval failed: %v", err)
			}
			if hits := relevantTitles(documentTitles(items), tc.relevant); hits == 0 {
				t.Fatalf("no relevant result for %q, got %v", tc.query, documentTitles(items))
			}
		})
	}
}

// TestHybridPrecisionBeatsOrganicBaseline proves checklist items 6 and 7 on a
// fixed query set: precision@k is measured for both retrievers and the hybrid
// path must beat the organic-v1 baseline and clear the declared floor.
func TestHybridPrecisionBeatsOrganicBaseline(t *testing.T) {
	repo := liveRepository(t)
	ctx := context.Background()
	var hybridTotal, organicTotal float64
	for _, tc := range fixedQuerySet {
		q, intent := searchQuery(tc.query)
		hybrid, err := repo.searchHybrid(ctx, q, intent, q.MarketCode, q.Locale, precisionK, 0)
		if err != nil {
			t.Fatalf("%s hybrid: %v", tc.query, err)
		}
		organic, err := repo.searchOrganic(ctx, q, intent, q.MarketCode, q.Locale, precisionK, 0)
		if err != nil {
			t.Fatalf("%s organic: %v", tc.query, err)
		}
		h := precisionAtK(hybrid, tc.relevant)
		o := precisionAtK(organic, tc.relevant)
		hybridTotal += h
		organicTotal += o
		t.Logf("%-20s hybrid p@%d=%.2f organic p@%d=%.2f hybrid=%v organic=%v",
			tc.query, precisionK, h, precisionK, o, documentTitles(hybrid), documentTitles(organic))
	}
	hybridAvg := hybridTotal / float64(len(fixedQuerySet))
	organicAvg := organicTotal / float64(len(fixedQuerySet))
	t.Logf("average p@%d hybrid=%.2f organic=%.2f", precisionK, hybridAvg, organicAvg)
	if hybridAvg <= organicAvg {
		t.Fatalf("hybrid precision %.2f did not beat organic baseline %.2f", hybridAvg, organicAvg)
	}
	if hybridAvg < declaredHybridPrecision {
		t.Fatalf("hybrid precision %.2f is below the declared target %.2f", hybridAvg, declaredHybridPrecision)
	}
}

// TestHybridSearchLatencyWithinDeclaredTarget proves checklist item 8 with the
// full Search path (rules + retrieval + history), not just the SQL query.
func TestHybridSearchLatencyWithinDeclaredTarget(t *testing.T) {
	repo := liveRepository(t)
	ctx := context.Background()
	// Warm the connection pool and prepared statements before sampling.
	for _, tc := range fixedQuerySet {
		q, intent := searchQuery(tc.query)
		if _, _, err := repo.Search(ctx, q, intent, ""); err != nil {
			t.Fatalf("warmup %s: %v", tc.query, err)
		}
	}
	samples := make([]time.Duration, 0, len(fixedQuerySet)*latencySampleIterations)
	for i := 0; i < latencySampleIterations; i++ {
		for _, tc := range fixedQuerySet {
			q, intent := searchQuery(tc.query)
			start := time.Now()
			items, version, err := repo.Search(ctx, q, intent, "")
			elapsed := time.Since(start)
			if err != nil {
				t.Fatalf("%s: %v", tc.query, err)
			}
			if version != RankVersionHybrid {
				t.Fatalf("%s used %s, want %s", tc.query, version, RankVersionHybrid)
			}
			if len(items) == 0 && len(tc.relevant) > 0 {
				t.Fatalf("%s returned no results on the live corpus", tc.query)
			}
			samples = append(samples, elapsed)
		}
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	p95 := samples[(len(samples)*95)/100]
	if len(samples)*95%100 == 0 && len(samples) > 0 {
		p95 = samples[len(samples)*95/100-1]
	}
	t.Logf("search latency p95=%s over %d samples (target %s)", p95, len(samples), searchLatencyTargetP95)
	if p95 > searchLatencyTargetP95 {
		t.Fatalf("p95 latency %s exceeds the declared target %s", p95, searchLatencyTargetP95)
	}
}

// TestPersonalizationIsScopedToTheRequestingUser proves checklist item 4: the
// history signal is per user, never shared, and absent for anonymous callers.
func TestPersonalizationIsScopedToTheRequestingUser(t *testing.T) {
	repo := liveRepository(t)
	ctx := context.Background()
	favA := repo.favorites(ctx, personalizationUserA)
	favB := repo.favorites(ctx, personalizationUserB)
	if len(favA) == 0 || len(favB) == 0 {
		t.Fatalf("expected both users to have order history, got A=%d B=%d", len(favA), len(favB))
	}
	for id := range favA {
		if favB[id] {
			t.Fatalf("entity %s leaked across users: history must stay scoped", id)
		}
	}
	if got := repo.favorites(ctx, personalizationUserEmpty); len(got) != 0 {
		t.Fatalf("user without orders must get no personalization, got %v", got)
	}
	if got := repo.favorites(ctx, "not-a-uuid"); len(got) != 0 {
		t.Fatalf("malformed subject must get no personalization, got %v", got)
	}
}

// TestExplicitFavoriteMerchantFeedsPersonalization proves the non-order half of
// checklist item 4: a customer can favour a merchant explicitly, that signal
// reaches personalization, and it never leaks to another customer.
func TestExplicitFavoriteMerchantFeedsPersonalization(t *testing.T) {
	repo := liveRepository(t)
	ctx := context.Background()
	const merchant = "d176ed74-66cb-4e5e-86f8-5ed1269a24be"

	if repo.favorites(ctx, personalizationUserA)[merchant] {
		t.Fatalf("%s already favourite %s: the preference proof needs a clean start", personalizationUserA, merchant)
	}
	beforeB := repo.favorites(ctx, personalizationUserB)
	res, err := repo.db.ExecContext(ctx,
		`INSERT INTO customer_favorite_merchants (customer_id, merchant_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`,
		personalizationUserA, merchant)
	if err != nil {
		t.Fatalf("seed explicit favourite: %v", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		t.Fatalf("explicit favourite already existed, refusing to reuse it as proof")
	}
	t.Cleanup(func() {
		if _, err := repo.db.ExecContext(context.Background(),
			`DELETE FROM customer_favorite_merchants WHERE customer_id=$1 AND merchant_id=$2`,
			personalizationUserA, merchant); err != nil {
			t.Logf("cleanup explicit favourite: %v", err)
		}
	})

	if !repo.favorites(ctx, personalizationUserA)[merchant] {
		t.Fatalf("explicit favourite %s did not reach personalization for %s", merchant, personalizationUserA)
	}
	afterB := repo.favorites(ctx, personalizationUserB)
	if len(afterB) != len(beforeB) || afterB[merchant] {
		t.Fatalf("explicit favourite of %s changed %s's signal: before=%d after=%d", personalizationUserA, personalizationUserB, len(beforeB), len(afterB))
	}
}

// TestFirstAvailableFallsBackToOrganic proves checklist item 5 without a
// database: only a real hybrid failure selects the organic retriever.
func TestFirstAvailableFallsBackToOrganic(t *testing.T) {
	hybridItems := []domain.Document{{EntityID: "hybrid"}}
	organicItems := []domain.Document{{EntityID: "organic"}}
	ok := func(items []domain.Document) func() ([]domain.Document, error) {
		return func() ([]domain.Document, error) { return items, nil }
	}
	failing := func() ([]domain.Document, error) { return nil, errors.New("index unavailable") }

	items, version, err := firstAvailable(ok(hybridItems), ok(organicItems))
	if err != nil || version != RankVersionHybrid || items[0].EntityID != "hybrid" {
		t.Fatalf("healthy hybrid must win: items=%v version=%s err=%v", items, version, err)
	}
	items, version, err = firstAvailable(failing, ok(organicItems))
	if err != nil || version != RankVersionOrganic || items[0].EntityID != "organic" {
		t.Fatalf("hybrid failure must fall back to organic: items=%v version=%s err=%v", items, version, err)
	}
	if _, _, err = firstAvailable(failing, failing); err == nil {
		t.Fatal("both retrievers failing must surface an error, not an empty result")
	}
}
