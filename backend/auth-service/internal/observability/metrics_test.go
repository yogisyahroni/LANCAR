package observability

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func TestRecordCourierKYCExposesResultAndReason(t *testing.T) {
	RecordCourierKYC("rejected", "face_mismatch")

	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	for _, family := range families {
		if family.GetName() != "tembus_auth_courier_kyc_verifications_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			labels := map[string]string{}
			for _, pair := range metric.GetLabel() {
				labels[pair.GetName()] = pair.GetValue()
			}
			if labels["result"] == "rejected" && labels["reason"] == "face_mismatch" {
				if metric.GetCounter().GetValue() < 1 {
					t.Fatalf("counter value = %v, want >= 1", metric.GetCounter().GetValue())
				}
				return
			}
		}
	}
	t.Fatal("tembus_auth_courier_kyc_verifications_total{result=rejected,reason=face_mismatch} not exposed")
}
