package domain

import "testing"

func int64Ptr(value int64) *int64 { return &value }

func TestFilterAvailablePaymentMethodsRespectsMarketCurrencyAndAmount(t *testing.T) {
	rows := []PaymentMethodOption{
		{MarketCode: "id-jk", Currency: "IDR", PaymentMethod: "qris", Provider: "doku", Enabled: true},
		{MarketCode: "id-jk", Currency: "IDR", PaymentMethod: "card", Provider: "midtrans", Enabled: true, MinAmountMinor: int64Ptr(10000), MaxAmountMinor: int64Ptr(5000000)},
		{MarketCode: "id-jk", Currency: "IDR", PaymentMethod: "va_bca", Provider: "doku", Enabled: false},
		{MarketCode: "sg", Currency: "SGD", PaymentMethod: "card", Provider: "midtrans", Enabled: true},
		{MarketCode: "id-jk", Currency: "USD", PaymentMethod: "card", Provider: "midtrans", Enabled: true},
	}

	got := FilterAvailablePaymentMethods(rows, " ID-JK ", "idr", 150000)
	if len(got) != 2 {
		t.Fatalf("available methods = %d, want 2: %+v", len(got), got)
	}
	if got[0].PaymentMethod != "qris" || got[1].PaymentMethod != "card" {
		t.Fatalf("catalog order not preserved: %+v", got)
	}
}

func TestFilterAvailablePaymentMethodsDropsDisabledAndImpossibleAmounts(t *testing.T) {
	row := PaymentMethodOption{
		MarketCode:     "id-jk",
		Currency:       "IDR",
		PaymentMethod:  "card",
		Provider:       "midtrans",
		Enabled:        true,
		MinAmountMinor: int64Ptr(10000),
		MaxAmountMinor: int64Ptr(5000000),
	}

	cases := []struct {
		name   string
		amount int64
		want   bool
	}{
		{"below minimum", 9999, false},
		{"at minimum", 10000, true},
		{"at maximum", 5000000, true},
		{"above maximum", 5000001, false},
		{"zero amount", 0, false},
		{"negative amount", -1, false},
	}
	for _, testCase := range cases {
		got := len(FilterAvailablePaymentMethods([]PaymentMethodOption{row}, "id-jk", "IDR", testCase.amount)) == 1
		if got != testCase.want {
			t.Fatalf("%s: available = %v, want %v", testCase.name, got, testCase.want)
		}
	}

	row.Enabled = false
	if row.AvailableFor("id-jk", "IDR", 100000) {
		t.Fatal("disabled method must never be available")
	}

	row.Enabled = true
	if row.AvailableFor("id-jk", "USD", 100000) {
		t.Fatal("currency mismatch must not be available")
	}
	if row.AvailableFor("sg", "IDR", 100000) {
		t.Fatal("market mismatch must not be available")
	}
}

func TestFilterAvailablePaymentMethodsWithNoBoundsAllowsAnyPositiveAmount(t *testing.T) {
	row := PaymentMethodOption{MarketCode: "id-jk", Currency: "IDR", PaymentMethod: "qris", Provider: "doku", Enabled: true}
	if !row.AvailableFor("id-jk", "IDR", 1) {
		t.Fatal("unbounded method should be available for any positive amount")
	}
	if empty := FilterAvailablePaymentMethods(nil, "id-jk", "IDR", 1); len(empty) != 0 {
		t.Fatalf("nil catalog = %+v", empty)
	}
}
