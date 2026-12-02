package domain

import "testing"

func TestUnderstandTypoAndIntent(t *testing.T) {
	got := Understand("ayam geprk", "id-ID")
	if got.CanonicalQuery != "ayam geprek" || got.Service != "food_delivery" {
		t.Fatalf("unexpected intent: %+v", got)
	}
}

// PARITY-2026-008: household-goods queries route to the grocery vertical
// without stealing existing food intent.
func TestUnderstandRoutesGroceryIntent(t *testing.T) {
	for _, q := range []string{"belanja sayur", "sembako murah", "grocery segar"} {
		if got := Understand(q, "id-ID"); got.Service != "grocery_delivery" {
			t.Fatalf("%q routed to %q, want grocery_delivery", q, got.Service)
		}
	}
	for _, q := range []string{"ayam geprek", "makan siang"} {
		if got := Understand(q, "id-ID"); got.Service != "food_delivery" {
			t.Fatalf("%q routed to %q, want food_delivery", q, got.Service)
		}
	}
}

// PARITY-2026-008: filter vertikal eksplisit tidak boleh diabaikan saat intent
// menebak vertikal lain (mis. "bayam" ditebak food, tetapi klien minta grocery).
func TestEffectiveServicePrefersExplicitRequest(t *testing.T) {
	cases := []struct{ requested, inferred, want string }{
		{"grocery_delivery", "food_delivery", "grocery_delivery"},
		{"", "grocery_delivery", "grocery_delivery"},
		{"", "", ""},
		{"food_delivery", "food_delivery", "food_delivery"},
	}
	for _, c := range cases {
		if got := EffectiveService(c.requested, c.inferred); got != c.want {
			t.Fatalf("EffectiveService(%q,%q)=%q want %q", c.requested, c.inferred, got, c.want)
		}
	}
}

func TestSuggestionsNeverExposeOtherUserData(t *testing.T) {
	got := Suggestions("ayam", []string{"ayam geprek"}, []string{"ayam bakar", "rahasia pengguna lain"})
	if len(got) != 2 || got[0] != "ayam geprek" || got[1] != "ayam bakar" {
		t.Fatalf("unexpected suggestions: %#v", got)
	}
}

func TestSponsoredSlotsDoNotRewriteOrganicOrder(t *testing.T) {
	organic := []Document{{EntityID: "organic-1"}, {EntityID: "organic-2"}}
	got := ApplySponsoredSlots(organic, []Document{{EntityID: "paid-1"}}, 1)
	if got[0].EntityID != "organic-1" || !got[1].Sponsored || got[2].EntityID != "organic-2" {
		t.Fatalf("unexpected slots: %#v", got)
	}
}
