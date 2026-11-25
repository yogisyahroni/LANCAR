package handler

import (
	"path/filepath"
	"testing"
)

func TestEfakturPeriodPattern(t *testing.T) {
	valid := []string{"2026-01", "2026-12", "1999-07"}
	for _, v := range valid {
		if !efakturPeriodPattern.MatchString(v) {
			t.Errorf("expected %q to be accepted", v)
		}
	}
	invalid := []string{"", "2026-13", "2026-00", "26-01", "2026-1", "2026-01/../x", "../2026-01", "2026-01 ", "2026-01\n"}
	for _, v := range invalid {
		if efakturPeriodPattern.MatchString(v) {
			t.Errorf("expected %q to be rejected", v)
		}
	}
}

func TestResolveExportPath(t *testing.T) {
	absExportDir, err := filepath.Abs(efakturExportDir)
	if err != nil {
		t.Fatalf("abs export dir: %v", err)
	}

	allowed := []string{
		"exports/efaktur_2026-01.csv",
		"./exports/efaktur_2026-01.csv",
		filepath.Join(absExportDir, "efaktur_2026-01.csv"),
	}
	for _, p := range allowed {
		got, ok := resolveExportPath(p)
		if !ok {
			t.Errorf("expected %q to be allowed", p)
			continue
		}
		if !filepath.IsAbs(got) {
			t.Errorf("expected absolute result for %q, got %q", p, got)
		}
	}

	denied := []string{
		"../main.go",
		"./exports/../../etc/passwd",
		"/etc/passwd",
		filepath.Join(absExportDir, "..", "main.go"),
	}
	for _, p := range denied {
		if got, ok := resolveExportPath(p); ok {
			t.Errorf("expected %q to be rejected, got %q", p, got)
		}
	}
}
