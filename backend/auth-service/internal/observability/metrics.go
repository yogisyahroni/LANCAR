package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// courierKYC is registered on the default registry that cmd/api serves at
// /metrics, so KYC outcomes land in the same scrape as the runtime metrics.
var courierKYC = promauto.NewCounterVec(prometheus.CounterOpts{
	Namespace: "tembus_auth",
	Name:      "courier_kyc_verifications_total",
	Help:      "Courier KTP verification outcomes by result and reason.",
}, []string{"result", "reason"})

// RecordCourierKYC counts one KTP verification outcome. Labels carry only a
// category and a reason code, never identity data.
func RecordCourierKYC(result, reason string) {
	if reason == "" {
		reason = "unknown"
	}
	courierKYC.WithLabelValues(result, reason).Inc()
}
