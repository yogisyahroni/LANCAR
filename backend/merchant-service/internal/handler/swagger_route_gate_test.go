package handler

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Gerbang anti-basi untuk anotasi Swagger merchant-service.
//
// Keadaan 2026-12-27: 85 rute terdaftar di cmd/api/main.go, hanya 35 yang punya
// anotasi `@Router` (50 belum). Menambah 50 anotasi berarti mengarang skema
// request, jadi yang bisa dibuktikan sekarang bukan kelengkapan, melainkan
// **tidak adanya anotasi basi**: setiap `@Router` harus menunjuk rute yang
// benar-benar dipasang proses.
//
// Cakupan dicetak supaya angkanya kelihatan dan tidak diam-diam dibaca sebagai
// kontrak lengkap.
var (
	routerAnnotationRe = regexp.MustCompile(`(?m)^//\s*@Router\s+(\S+)`)
	registeredPathRe   = regexp.MustCompile(`mux\.Handle(?:Func)?\(\s*"([^"]+)"`)
)

// normalizeRoute membuang prefix versi supaya anotasi yang menulis /api/v1
// dan yang tidak menulisnya diperbandingkan setara.
func normalizeRoute(p string) string {
	return strings.TrimPrefix(p, "/api/v1")
}

func collectMatches(t *testing.T, pattern *regexp.Regexp, files ...string) map[string]struct{} {
	t.Helper()

	seen := map[string]struct{}{}
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("cannot read %s: %v", file, err)
		}
		for _, m := range pattern.FindAllStringSubmatch(string(source), -1) {
			seen[normalizeRoute(m[1])] = struct{}{}
		}
	}
	return seen
}

func TestSwaggerAnnotationsNotStale(t *testing.T) {
	handlerFiles, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("cannot list handler files: %v", err)
	}
	var sources []string
	for _, file := range handlerFiles {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		sources = append(sources, file)
	}
	if len(sources) == 0 {
		t.Fatal("no handler source files found; the gate would pass vacuously")
	}

	annotated := collectMatches(t, routerAnnotationRe, sources...)
	if len(annotated) == 0 {
		t.Fatal("no @Router annotation found; the gate would pass vacuously")
	}

	registered := collectMatches(t, registeredPathRe, filepath.Join("..", "..", "cmd", "api", "main.go"))
	if len(registered) == 0 {
		t.Fatal("no route registration extracted from cmd/api/main.go; the gate would pass vacuously")
	}

	var stale []string
	for path := range annotated {
		if _, ok := registered[path]; !ok {
			stale = append(stale, path)
		}
	}
	sort.Strings(stale)

	if len(stale) > 0 {
		t.Errorf("%d anotasi @Router menunjuk rute yang TIDAK terdaftar di cmd/api/main.go: %v\n"+
			"Perbaiki anotasinya atau daftarkan rutenya — jangan biarkan dokumen menjanjikan endpoint yang tidak ada.",
			len(stale), stale)
	}

	missing := 0
	for path := range registered {
		if _, ok := annotated[path]; !ok {
			missing++
		}
	}

	// Bukan target, hanya keadaan yang dilaporkan apa adanya.
	t.Logf("anotasi @Router: %d unik, terdaftar: %d, tanpa anotasi: %d, basi: %d",
		len(annotated), len(registered), missing, len(stale))
}
