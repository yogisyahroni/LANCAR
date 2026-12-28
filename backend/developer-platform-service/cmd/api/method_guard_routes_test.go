package main

import (
	"os"
	"strings"
	"testing"
)

// TestProbeRoutesEnforceGet mengunci penjagaan metode pada dua rute probe
// developer-platform-service. Sebelumnya keduanya menerima metode apa pun.
//
// Metode GET diambil dari pemanggil nyata (dibaca di run ini), bukan tebakan:
//
//	/health  GET  developer-platform-service/Dockerfile:18 (wget -qO- .../health)
//	/ready   GET  docker-compose.yml:867 + docker-compose.prod.yml:530 (wget -qO- .../ready)
func TestProbeRoutesEnforceGet(t *testing.T) {
	source, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("main.go tidak terbaca: %v", err)
	}
	lines := strings.Split(string(source), "\n")

	for _, path := range []string{"/health", "/ready"} {
		t.Run(path, func(t *testing.T) {
			needle := `mux.HandleFunc("` + path + `"`
			var found string
			for _, line := range lines {
				if strings.Contains(line, needle) {
					found = line
					break
				}
			}
			if found == "" {
				t.Fatalf("rute %s tidak ditemukan di main.go", path)
			}
			if !strings.Contains(found, "platform.RequireMethod(http.MethodGet,") {
				t.Errorf("rute %s belum menegakkan metode GET: %s", path, strings.TrimSpace(found))
			}
		})
	}
}
