package domain

import (
	"errors"
	"testing"
	"time"
)

func TestParseVerticalAvailabilityPolicy(t *testing.T) {
	cases := []struct {
		name     string
		enabled  string
		markets  string
		wantOn   bool
		wantOff  string
		wantMark string
	}{
		{name: "empty config keeps grocery enabled", wantOn: true},
		{name: "explicit false disables non-default verticals", enabled: "false", wantOn: false},
		{name: "off spelling is honoured", enabled: " OFF ", wantOn: false},
		{name: "vertical list is normalised", markets: "", wantOn: true, wantOff: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := ParseVerticalAvailabilityPolicy(tc.enabled, "", tc.markets)
			if p.Enabled != tc.wantOn {
				t.Fatalf("Enabled=%v want %v", p.Enabled, tc.wantOn)
			}
		})
	}

	p := ParseVerticalAvailabilityPolicy("", " Grocery ; Pharmacy ", " ID-JK , id-bb ")
	if !p.DisabledVerticals["grocery"] || !p.DisabledVerticals["pharmacy"] {
		t.Fatalf("disabled verticals not normalised: %v", p.DisabledVerticals)
	}
	if !p.DisabledMarkets["id-jk"] || !p.DisabledMarkets["id-bb"] {
		t.Fatalf("disabled markets not lowercased: %v", p.DisabledMarkets)
	}
}

func TestVerticalAvailabilityPolicyAllows(t *testing.T) {
	cases := []struct {
		name     string
		policy   VerticalAvailabilityPolicy
		vertical string
		market   string
		want     bool
	}{
		{name: "default policy allows grocery", policy: ParseVerticalAvailabilityPolicy("", "", ""), vertical: VerticalGrocery, market: "ID-JK", want: true},
		{name: "food survives global kill switch", policy: ParseVerticalAvailabilityPolicy("false", "", ""), vertical: VerticalFood, market: "ID-JK", want: true},
		{name: "global kill switch blocks grocery", policy: ParseVerticalAvailabilityPolicy("false", "", ""), vertical: VerticalGrocery, market: "ID-JK", want: false},
		{name: "disabled vertical blocks grocery everywhere", policy: ParseVerticalAvailabilityPolicy("", "grocery", ""), vertical: VerticalGrocery, market: "ID-BB", want: false},
		{name: "disabled market blocks grocery only there", policy: ParseVerticalAvailabilityPolicy("", "", "id-jk"), vertical: VerticalGrocery, market: "id-jk", want: false},
		{name: "other market stays open", policy: ParseVerticalAvailabilityPolicy("", "", "id-jk"), vertical: VerticalGrocery, market: "ID-BB", want: true},
		{name: "disabled market never blocks food", policy: ParseVerticalAvailabilityPolicy("", "", "id-jk"), vertical: VerticalFood, market: "ID-JK", want: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.policy.Allows(tc.vertical, tc.market); got != tc.want {
				t.Fatalf("Allows(%q,%q)=%v want %v", tc.vertical, tc.market, got, tc.want)
			}
		})
	}
}

func TestNormalizeVertical(t *testing.T) {
	cases := map[string]string{
		"":         VerticalFood,
		"food":     VerticalFood,
		" GROCERY": VerticalGrocery,
		"grocery":  VerticalGrocery,
		"unknown":  VerticalFood,
	}
	for in, want := range cases {
		if got := NormalizeVertical(in); got != want {
			t.Fatalf("NormalizeVertical(%q)=%q want %q", in, got, want)
		}
	}
}

func TestValidateGroceryItem(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	future := now.Add(24 * time.Hour)
	past := now.Add(-time.Hour)
	weight := 500
	yes := true

	base := func() FoodMenuItemInfo {
		return FoodMenuItemInfo{TemperatureClass: TemperatureAmbient, WeightGrams: &weight}
	}

	t.Run("ambient item without expiry is fine", func(t *testing.T) {
		item := base()
		if err := ValidateGroceryItem(item, &yes, now); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("chilled item requires expiry", func(t *testing.T) {
		item := base()
		item.TemperatureClass = TemperatureChilled
		if err := ValidateGroceryItem(item, &yes, now); !errors.Is(err, ErrGroceryExpiryInvalid) {
			t.Fatalf("expected expiry error, got %v", err)
		}
	})

	t.Run("chilled item with future expiry passes", func(t *testing.T) {
		item := base()
		item.TemperatureClass = TemperatureChilled
		item.ExpiresAt = &future
		if err := ValidateGroceryItem(item, &yes, now); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("expired item is rejected", func(t *testing.T) {
		item := base()
		item.ExpiresAt = &past
		if err := ValidateGroceryItem(item, &yes, now); !errors.Is(err, ErrGroceryExpiryInvalid) {
			t.Fatalf("expected expiry error, got %v", err)
		}
	})

	t.Run("unknown temperature class is rejected", func(t *testing.T) {
		item := base()
		item.TemperatureClass = "lukewarm"
		if err := ValidateGroceryItem(item, &yes, now); !errors.Is(err, ErrGroceryTemperatureInvalid) {
			t.Fatalf("expected temperature error, got %v", err)
		}
	})

	t.Run("missing weight is rejected", func(t *testing.T) {
		item := FoodMenuItemInfo{TemperatureClass: TemperatureAmbient}
		if err := ValidateGroceryItem(item, &yes, now); !errors.Is(err, ErrGroceryWeightInvalid) {
			t.Fatalf("expected weight error, got %v", err)
		}
	})

	t.Run("zero weight is rejected", func(t *testing.T) {
		zero := 0
		item := base()
		item.WeightGrams = &zero
		if err := ValidateGroceryItem(item, &yes, now); !errors.Is(err, ErrGroceryWeightInvalid) {
			t.Fatalf("expected weight error, got %v", err)
		}
	})

	t.Run("undecided substitute is rejected", func(t *testing.T) {
		item := base()
		if err := ValidateGroceryItem(item, nil, now); !errors.Is(err, ErrGrocerySubstituteUndecided) {
			t.Fatalf("expected substitute error, got %v", err)
		}
	})
}

func TestGroceryLineWeightGrams(t *testing.T) {
	weight := 250
	item := FoodMenuItemInfo{WeightGrams: &weight}

	if got := GroceryLineWeightGrams(item, 4); got != 1000 {
		t.Fatalf("quantity 4 of 250g = %d want 1000", got)
	}
	if got := GroceryLineWeightGrams(item, 0); got != 0 {
		t.Fatalf("zero quantity must weigh 0, got %d", got)
	}
	if got := GroceryLineWeightGrams(FoodMenuItemInfo{}, 3); got != 0 {
		t.Fatalf("missing weight must weigh 0, got %d", got)
	}
}

func TestCanonicalServiceCategoryForGrocery(t *testing.T) {
	cases := []struct {
		name string
		o    Order
	}{
		{name: "explicit category", o: Order{ServiceCategory: CanonicalGrocery}},
		{name: "legacy delivery subtype", o: Order{ServiceSubType: "grocery_delivery"}},
		{name: "pickup subtype", o: Order{ServiceSubType: "grocery_pickup"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CanonicalServiceCategoryFor(&tc.o)
			if got == nil || *got != CanonicalGrocery {
				t.Fatalf("category=%v want grocery", got)
			}
			meta := BuildOrderServiceMetadata(&tc.o)
			if meta.Food == nil || meta.Food.Vertical != VerticalGrocery {
				t.Fatalf("metadata food facts must carry grocery vertical: %+v", meta.Food)
			}
		})
	}
}
