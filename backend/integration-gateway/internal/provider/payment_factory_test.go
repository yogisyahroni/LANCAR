package provider

import "testing"

func TestGetPaymentProviderRejectsUnknownNames(t *testing.T) {
	if _, err := GetPaymentProvider("  "); err == nil {
		t.Fatal("an empty provider with no ACTIVE_PAYMENT_PROVIDER must fail instead of guessing")
	}
	for _, name := range []string{"midtrans", "XENDIT", " xendit ", "DOKU"} {
		if _, err := GetPaymentProvider(name); err != nil {
			t.Fatalf("supported provider %q must resolve: %v", name, err)
		}
	}
}
