package repository

import (
	"math"
	"strconv"
	"strings"
)

// RankingWeights mixes the two retrieval signals into one rank score:
// lexical is ts_rank_cd over the generated search_vector, fuzzy is pg_trgm
// title similarity. Weights are normalized so the score stays in [0,1].
type RankingWeights struct {
	Lexical float64
	Fuzzy   float64
}

const (
	defaultLexicalWeight = 0.55
	defaultFuzzyWeight   = 0.45
)

// LoadRankingWeights reads the deploy-time weights. A missing, invalid or
// negative value reverts the whole pair to the defaults, and the pair is
// normalized to sum to 1 so an operator cannot scale every score out of range.
// Half-applied weights would silently re-rank the catalog, so the pair is
// treated as one setting.
func LoadRankingWeights(getenv func(string) string) RankingWeights {
	defaults := RankingWeights{Lexical: defaultLexicalWeight, Fuzzy: defaultFuzzyWeight}
	lexical, ok := parseWeight(getenv("SEARCH_LEXICAL_WEIGHT"), defaultLexicalWeight)
	if !ok {
		return defaults
	}
	fuzzy, ok := parseWeight(getenv("SEARCH_FUZZY_WEIGHT"), defaultFuzzyWeight)
	if !ok {
		return defaults
	}
	sum := lexical + fuzzy
	if sum <= 0 {
		return defaults
	}
	return RankingWeights{Lexical: lexical / sum, Fuzzy: fuzzy / sum}
}

func parseWeight(raw string, fallback float64) (float64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback, true
	}
	value, err := strconv.ParseFloat(raw, 64)
	// Zero is rejected too: silently disabling one signal is a ranking change
	// nobody reviewed, so it reverts the pair to the defaults.
	if err != nil || value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}
	return value, true
}
