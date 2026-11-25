package service

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseWarmCorridors_ValidAndMalformed(t *testing.T) {
	raw := strings.Join([]string{
		"-6.2,106.8,-6.21,106.83,tembus_instant",
		"  -6.3 , 106.9 , -6.31 , 106.93 , food_delivery  ",
		"not-a-corridor",
		"-6.4,abc,-6.41,106.93,tembus_instant",
		"-6.5,107.0,-6.51,107.03,",
		"",
	}, ";")

	corridors := ParseWarmCorridors(raw)
	if len(corridors) != 2 {
		t.Fatalf("expected 2 valid corridors, got %d: %+v", len(corridors), corridors)
	}
	if corridors[0].Model != "tembus_instant" || corridors[0].PickupLat != -6.2 || corridors[0].DropoffLng != 106.83 {
		t.Errorf("first corridor parsed wrong: %+v", corridors[0])
	}
	if corridors[1].Model != "food_delivery" || corridors[1].PickupLng != 106.9 {
		t.Errorf("second corridor parsed wrong: %+v", corridors[1])
	}
}

func TestParseWarmCorridors_CappedAtLimit(t *testing.T) {
	entries := make([]string, 0, quoteCacheMaxCorridors+10)
	for i := 0; i < quoteCacheMaxCorridors+10; i++ {
		entries = append(entries, fmt.Sprintf("-6.2,106.8,-6.21,106.83,tembus_instant"))
	}

	corridors := ParseWarmCorridors(strings.Join(entries, ";"))
	if len(corridors) != quoteCacheMaxCorridors {
		t.Errorf("expected the cap %d to hold, got %d", quoteCacheMaxCorridors, len(corridors))
	}
}

func TestParseWarmCorridors_Empty(t *testing.T) {
	if got := ParseWarmCorridors(""); len(got) != 0 {
		t.Errorf("expected no corridors for empty input, got %d", len(got))
	}
}
