package domain

import "os"

// LEG-2026-001 decision 5 rollout: the old relay_score JSON key is served as
// a deprecated alias for one release window so installed Android clients keep
// rendering their performance screen. Flipping
// DEPRECATED_RELAY_SCORE_ALIAS=off closes the window: the alias keys vanish
// from responses without any further code change. Default is on — the
// shipped behavior — and an invalid value is treated as on (fail-open toward
// client compatibility).
func DeprecatedRelayScoreAliasEnabled() bool {
	switch os.Getenv("DEPRECATED_RELAY_SCORE_ALIAS") {
	case "off", "false", "0":
		return false
	default:
		return true
	}
}
