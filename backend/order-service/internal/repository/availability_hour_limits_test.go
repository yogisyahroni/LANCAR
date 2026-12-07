package repository

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// RH-014: dispatch eligibility must exclude drivers past the hour limit or
// still inside the mandatory break. The policy lives in the SQL function
// driver_hour_limit_state; these tests pin the query wiring and config.

func TestLoadDriverHourLimitConfigDefaultsAreConservative(t *testing.T) {
	t.Setenv("DRIVER_MAX_CONTINUOUS_MINUTES", "")
	t.Setenv("DRIVER_MANDATORY_BREAK_MINUTES", "")
	t.Setenv("DRIVER_HOUR_WARN_RATIO", "")
	cfg := loadDriverHourLimitConfig()
	if cfg.maxContinuousMinutes != 240 {
		t.Fatalf("default max continuous must be 240 (UNVERIFIED), got %d", cfg.maxContinuousMinutes)
	}
	if cfg.mandatoryBreakMinutes != 30 {
		t.Fatalf("default mandatory break must be 30 (UNVERIFIED), got %d", cfg.mandatoryBreakMinutes)
	}
	if cfg.warnRatio != "0.8" {
		t.Fatalf("default warn ratio must be 0.8, got %q", cfg.warnRatio)
	}
}

func TestLoadDriverHourLimitConfigRejectsInvalidValues(t *testing.T) {
	t.Setenv("DRIVER_MAX_CONTINUOUS_MINUTES", "-5")
	t.Setenv("DRIVER_MANDATORY_BREAK_MINUTES", "abc")
	t.Setenv("DRIVER_HOUR_WARN_RATIO", "1.5")
	cfg := loadDriverHourLimitConfig()
	if cfg.maxContinuousMinutes != 240 || cfg.mandatoryBreakMinutes != 30 || cfg.warnRatio != "0.8" {
		t.Fatalf("invalid env values must fall back to defaults, got %+v", cfg)
	}
}

func TestLoadDriverHourLimitConfigAcceptsOverrides(t *testing.T) {
	t.Setenv("DRIVER_MAX_CONTINUOUS_MINUTES", "300")
	t.Setenv("DRIVER_MANDATORY_BREAK_MINUTES", "45")
	t.Setenv("DRIVER_HOUR_WARN_RATIO", "0.9")
	cfg := loadDriverHourLimitConfig()
	if cfg.maxContinuousMinutes != 300 || cfg.mandatoryBreakMinutes != 45 || cfg.warnRatio != "0.9" {
		t.Fatalf("valid overrides must be used, got %+v", cfg)
	}
}

func TestRideDispatchExcludesHourLimitedDrivers(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewAvailabilityRepository(db).(*availabilityRepo)

	rows := sqlmock.NewRows([]string{"courier_id", "full_name", "phone_number", "distance_km", "vehicle_type", "rating"})
	// Args order: lat, lng, serviceSubType (x2 for join + category), radius,
	// then the three hour-limit thresholds.
	mock.ExpectQuery(regexp.QuoteMeta("driver_hour_limit_state")).
		WithArgs(106.0, -6.0, "can_ride", "can_ride", 5.0, 240, 30, "0.8").
		WillReturnRows(rows)

	if _, err := repo.FindCouriersByCapability(context.Background(), "can_ride", 5.0, 106.0, -6.0); err != nil {
		t.Fatalf("FindCouriersByCapability: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("hour-limit gate must be applied on the ride dispatch query: %v", err)
	}
}

func TestRideDispatchHourLimitAllowListLiteral(t *testing.T) {
	// The predicate must allow 'ok', 'warning', and 'active_trip_protected'
	// (an in-flight trip is protected, RH-014.4) and exclude 'forced_offline'
	// and 'break_required'. Pinned as a literal so the allow-list cannot drift.
	repo := NewAvailabilityRepository(nil).(*availabilityRepo)
	_ = repo // the literal below is the contract
	allowed := []string{"'ok'", "'warning'", "'active_trip_protected'"}
	for _, state := range allowed {
		if !strings.Contains(hourLimitDispatchPredicate, state) {
			t.Fatalf("hour-limit dispatch predicate must allow %s", state)
		}
	}
	if strings.Contains(hourLimitDispatchPredicate, "'forced_offline'") || strings.Contains(hourLimitDispatchPredicate, "'break_required'") {
		t.Fatal("hour-limit dispatch predicate must not allow forced_offline or break_required")
	}
}
