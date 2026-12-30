package provider

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"tembus/integration-gateway/internal/domain"
)

var (
	midtransProv domain.PaymentProvider
	xenditProv   domain.PaymentProvider
	dokuProv     domain.PaymentProvider
	once         sync.Once
)

func initProviders() {
	once.Do(func() {
		midtransProv = NewMidtransProvider()
		xenditProv = NewXenditProvider()
		dokuProv = NewDokuProvider()
	})
}

// GetPaymentProvider returns a PaymentProvider based on the given provider name
func GetPaymentProvider(providerName string) (domain.PaymentProvider, error) {
	initProviders()

	if providerName == "" {
		providerName = os.Getenv("ACTIVE_PAYMENT_PROVIDER")
	}

	switch strings.ToLower(strings.TrimSpace(providerName)) {
	case "midtrans":
		return midtransProv, nil
	case "xendit":
		return xenditProv, nil
	case "doku":
		return dokuProv, nil
	default:
		// Silently selecting an acquirer would charge through a provider the
		// caller never asked for, so an unknown name is an error.
		return nil, fmt.Errorf("unsupported payment provider %q", providerName)
	}
}
