package middleware

import "testing"

func TestEnvIntFallsBackOnMissingOrInvalidOverride(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  int
	}{
		{"unset", "", 100},
		{"non-numeric", "many", 100},
		{"zero", "0", 100},
		{"negative", "-5", 100},
		{"valid", "25000", 25000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TEST_RATE_LIMIT_OVERRIDE", tc.value)
			if got := envInt("TEST_RATE_LIMIT_OVERRIDE", 100); got != tc.want {
				t.Fatalf("envInt(%q) = %d, want %d", tc.value, got, tc.want)
			}
		})
	}
}
