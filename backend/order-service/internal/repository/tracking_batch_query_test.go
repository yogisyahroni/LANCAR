package repository

import (
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// ADR 0004 D2: the batched GPS log write is a hand-built multi-row INSERT.
//
// The realistic defect in that kind of statement is a placeholder that does not
// line up with its argument: a duplicated $n silently writes the same value to
// two columns, a skipped $n fails at runtime only when a batch reaches the
// database, and both are invisible in a unit test that mocks the repository.
//
// These tests check the generated statement directly, with no database involved.

var gpsLogPlaceholder = regexp.MustCompile(`\$(\d+)`)

func gpsLogEntries(n int) []domain.GPSLogEntry {
	base := time.Now().Add(-time.Duration(n) * time.Minute)
	entries := make([]domain.GPSLogEntry, 0, n)
	for i := 0; i < n; i++ {
		orderID := uuid.New()
		entries = append(entries, domain.GPSLogEntry{
			OrderID: &orderID,
			Location: domain.GPSLocation{
				Latitude:  -6.2 + float64(i)/1000,
				Longitude: 106.8 + float64(i)/1000,
				Accuracy:  8,
				Speed:     12.5,
				Heading:   90,
				Timestamp: base.Add(time.Duration(i) * time.Second),
			},
			IsSpoofed: i%2 == 1,
			Telemetry: &domain.GPSIntegrityTelemetry{
				RiskScore:          float64(i),
				RiskLevel:          "VALID",
				MockSettingEnabled: i == 0,
				FakeGpsApps:        []string{"mock-app"},
			},
		})
	}
	return entries
}

func TestBuildGPSLogBatchQueryPlaceholdersMatchArguments(t *testing.T) {
	for n := 1; n <= 5; n++ {
		courierID := uuid.New()
		query, args := buildGPSLogBatchQuery(courierID, gpsLogEntries(n), nil)

		seen := make(map[int]bool)
		maxPlaceholder := 0
		for _, match := range gpsLogPlaceholder.FindAllStringSubmatch(query, -1) {
			idx, err := strconv.Atoi(match[1])
			if err != nil {
				t.Fatalf("n=%d: unparsable placeholder %q", n, match[0])
			}
			seen[idx] = true
			if idx > maxPlaceholder {
				maxPlaceholder = idx
			}
		}

		if maxPlaceholder != len(args) {
			t.Fatalf("n=%d: highest placeholder is $%d but %d arguments were bound",
				n, maxPlaceholder, len(args))
		}
		for i := 1; i <= len(args); i++ {
			if !seen[i] {
				t.Fatalf("n=%d: placeholder $%d is never used; the value is bound but never written", n, i)
			}
		}
		if len(args) != 1+n*20 {
			t.Fatalf("n=%d: bound %d arguments, want 1 shared courier id + 20 per point = %d",
				n, len(args), 1+n*20)
		}
		if got, ok := args[0].(uuid.UUID); !ok || got != courierID {
			t.Fatalf("n=%d: argument 1 = %v, want the shared courier id %v", n, args[0], courierID)
		}
		if count := regexp.MustCompile(`ST_SetSRID`).FindAllStringIndex(query, -1); len(count) != n {
			t.Fatalf("n=%d: %d point constructs, want one per point", n, len(count))
		}
	}
}

func TestBuildGPSLogBatchQueryKeepsPointOrder(t *testing.T) {
	entries := gpsLogEntries(3)
	// ADR 0004 D3: the row now binds a resolved leg id, not a correlated
	// subquery. Give every point its own leg so a swapped mapping is visible.
	legIDs := make(map[uuid.UUID]uuid.UUID, len(entries))
	for _, entry := range entries {
		legIDs[*entry.OrderID] = uuid.New()
	}
	_, args := buildGPSLogBatchQuery(uuid.New(), entries, legIDs)

	// Per point the row binds, in order: order_leg_id, longitude, latitude, ...
	for i, entry := range entries {
		offset := 1 + i*20
		if args[offset] != legIDs[*entry.OrderID] {
			t.Fatalf("point %d: order_leg_id argument = %v, want %v", i, args[offset], legIDs[*entry.OrderID])
		}
		if lng, ok := args[offset+1].(float64); !ok || lng != entry.Location.Longitude {
			t.Fatalf("point %d: longitude argument = %v, want %v (ST_MakePoint takes lng before lat)",
				i, args[offset+1], entry.Location.Longitude)
		}
		if lat, ok := args[offset+2].(float64); !ok || lat != entry.Location.Latitude {
			t.Fatalf("point %d: latitude argument = %v, want %v", i, args[offset+2], entry.Location.Latitude)
		}
	}
}

// An order with no active leg, and a point with no order at all, must both store
// NULL order_leg_id. That is the old subquery's behaviour and it has to survive
// the move to a batch-level resolution.
func TestBuildGPSLogBatchQueryHandlesMissingLeg(t *testing.T) {
	orderWithoutLeg := uuid.New()
	entries := []domain.GPSLogEntry{
		{Location: domain.GPSLocation{Latitude: -6.2, Longitude: 106.8, Timestamp: time.Now()}},
		{OrderID: &orderWithoutLeg, Location: domain.GPSLocation{Latitude: -6.21, Longitude: 106.81, Timestamp: time.Now()}},
	}
	// The map resolves a different order only, so neither entry has a leg.
	_, args := buildGPSLogBatchQuery(uuid.New(), entries, map[uuid.UUID]uuid.UUID{uuid.New(): uuid.New()})

	if args[1] != nil {
		t.Fatalf("point 0 order_leg_id argument = %v, want nil (no order at all)", args[1])
	}
	if got := args[1+20]; got != nil {
		t.Fatalf("point 1 order_leg_id argument = %v, want nil (order has no active leg)", got)
	}
	// Defaults must match the single-row writer so the two paths cannot drift.
	if args[10] != "VALID" {
		t.Fatalf("default risk level = %v, want VALID", args[10])
	}
	if args[11] != false || args[12] != false || args[13] != false {
		t.Fatalf("default device flags = %v/%v/%v, want all false", args[11], args[12], args[13])
	}
}
