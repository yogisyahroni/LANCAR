package handler

import (
	"encoding/json"
	"testing"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/service"
)

// RH-022/023: the customer app parses `zone_code` and `classes`. A PascalCase
// payload silently produced an empty class list on the device, so the wire
// shape is pinned here.
func TestRideServiceClassesWireShapeIsSnakeCase(t *testing.T) {
	payload := service.RideServiceClassesResult{
		ZoneCode: "JKT-SEL",
		Classes: []domain.RideServiceClassOption{
			{ServiceClass: "RH_MOTOR_HEMAT", VehicleType: "MOTOR", PositionPct: 0, AvailableForZone: true},
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, ok := decoded["zone_code"]; !ok {
		t.Fatalf("payload must expose zone_code, got keys %v", keysOf(decoded))
	}
	if _, ok := decoded["classes"]; !ok {
		t.Fatalf("payload must expose classes, got keys %v", keysOf(decoded))
	}
	if _, ok := decoded["ZoneCode"]; ok {
		t.Fatal("PascalCase ZoneCode must never reach the client")
	}
}

func keysOf(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
