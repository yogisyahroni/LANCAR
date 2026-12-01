package repository

import (
	"math"
	"testing"

	"tembus/search-service/internal/domain"
)

func TestLoadRankingWeightsDefaultsAndNormalizes(t *testing.T) {
	cases := []struct {
		name         string
		env          map[string]string
		wantLexical  float64
		wantFuzzy    float64
		tolerance    float64
	}{
		{name: "defaults", env: map[string]string{}, wantLexical: 0.55, wantFuzzy: 0.45, tolerance: 1e-9},
		{name: "explicit", env: map[string]string{"SEARCH_LEXICAL_WEIGHT": "0.7", "SEARCH_FUZZY_WEIGHT": "0.3"}, wantLexical: 0.7, wantFuzzy: 0.3, tolerance: 1e-9},
		{name: "normalizes", env: map[string]string{"SEARCH_LEXICAL_WEIGHT": "3", "SEARCH_FUZZY_WEIGHT": "1"}, wantLexical: 0.75, wantFuzzy: 0.25, tolerance: 1e-9},
		{name: "invalid lexical falls back", env: map[string]string{"SEARCH_LEXICAL_WEIGHT": "abc", "SEARCH_FUZZY_WEIGHT": "1"}, wantLexical: 0.55, wantFuzzy: 0.45, tolerance: 1e-9},
		{name: "negative rejected", env: map[string]string{"SEARCH_LEXICAL_WEIGHT": "-1", "SEARCH_FUZZY_WEIGHT": "1"}, wantLexical: 0.55, wantFuzzy: 0.45, tolerance: 1e-9},
		{name: "both zero falls back", env: map[string]string{"SEARCH_LEXICAL_WEIGHT": "0", "SEARCH_FUZZY_WEIGHT": "0"}, wantLexical: 0.55, wantFuzzy: 0.45, tolerance: 1e-9},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := LoadRankingWeights(func(k string) string { return tc.env[k] })
			if math.Abs(got.Lexical-tc.wantLexical) > tc.tolerance || math.Abs(got.Fuzzy-tc.wantFuzzy) > tc.tolerance {
				t.Fatalf("weights = %+v, want lexical %v fuzzy %v", got, tc.wantLexical, tc.wantFuzzy)
			}
			if math.Abs(got.Lexical+got.Fuzzy-1) > tc.tolerance {
				t.Fatalf("weights do not sum to 1: %+v", got)
			}
		})
	}
}

func TestApplyPersonalBoostOnlyBreaksNearTies(t *testing.T) {
	items := []domain.Document{
		{EntityID: "a", RankScore: 0.50},
		{EntityID: "b", RankScore: 0.48},
		{EntityID: "c", RankScore: 0.10},
	}
	got := applyPersonalBoost(items, map[string]bool{"b": true})
	if got[0].EntityID != "b" || math.Abs(got[0].RankScore-0.51) > 1e-9 {
		t.Fatalf("favorited entity should lead with the bounded boost: %+v", got)
	}
	if got[1].EntityID != "a" || got[2].EntityID != "c" {
		t.Fatalf("non-favorited order must be preserved: %+v", got)
	}
	if items[0].EntityID != "a" || items[0].RankScore != 0.50 {
		t.Fatalf("input slice must not be mutated: %+v", items)
	}
}

func TestApplyPersonalBoostCannotLiftAFarMatch(t *testing.T) {
	items := []domain.Document{
		{EntityID: "a", RankScore: 0.50},
		{EntityID: "z", RankScore: 0.10},
	}
	got := applyPersonalBoost(items, map[string]bool{"z": true})
	if got[0].EntityID != "a" {
		t.Fatalf("personalBoost must not outrank a clearly better match: %+v", got)
	}
	if math.Abs(got[1].RankScore-0.13) > 1e-9 {
		t.Fatalf("boost magnitude must stay %v: %+v", personalBoost, got)
	}
}

func TestApplyMerchandisingRulesPromotedSlotsAreCapped(t *testing.T) {
	items := []domain.Document{
		{EntityID: "organic-1", Title: "one", RankScore: 0.9},
		{EntityID: "organic-2", Title: "two", RankScore: 0.8},
		{EntityID: "organic-3", Title: "three", RankScore: 0.7},
		{EntityID: "organic-4", Title: "four", RankScore: 0.6},
	}
	rules := []domain.MerchandisingRule{
		{EntityID: "organic-1", Action: "pin"},
		{EntityID: "organic-2", Action: "pin"},
		{EntityID: "organic-3", Action: "pin"},
		{EntityID: "organic-4", Action: "pin"},
	}
	got := applyMerchandisingRules(items, rules, domain.Query{}, domain.Intent{})
	if len(got) != len(items) {
		t.Fatalf("promoted cap must not drop results: got %d want %d", len(got), len(items))
	}
	if got[0].EntityID != "organic-1" || got[1].EntityID != "organic-2" || got[2].EntityID != "organic-3" {
		t.Fatalf("only the documented promoted slots may lead: %+v", got)
	}
	if got[3].EntityID != "organic-4" {
		t.Fatalf("promotion past the cap keeps organic position: %+v", got)
	}
}
