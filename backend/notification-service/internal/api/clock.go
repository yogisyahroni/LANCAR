package api

import "time"

// clock is overridable in tests for deterministic timestamps.
var timeNowUTC = func() time.Time { return time.Now().UTC() }
