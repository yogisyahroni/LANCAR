package contract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Gerbang path (openapi_contract_test.go) hanya membandingkan himpunan path.
// Akibatnya penanda `x-method-source: handler-guard` bisa menyimpang dari kode
// tanpa membuat CI merah — metode kontrak hanya dipercaya, tidak ditegakkan.
//
// Test ini menutup celah itu: untuk setiap operasi yang mengaku
// `handler-guard`, ia membaca handler yang disebut di `description`, lalu
// memastikan guard untuk metode yang tercatat benar-benar ada di body handler.
// Operasi `unverified` dilewati secara sadar dan dihitung, supaya jumlahnya
// kelihatan dan tidak diam-diam bertambah.
var (
	handlerNameRe = regexp.MustCompile("Handler: `([A-Za-z0-9_]+)`")
	funcDefAllRe  = regexp.MustCompile(
		`(?m)^func\s*\([^)]*\)\s*([A-Za-z_][A-Za-z0-9_]*)\s*\(\s*w\s+http\.ResponseWriter`,
	)
	methodNotGuard = regexp.MustCompile(`r\.Method\s*!=\s*http\.Method([A-Za-z]+)`)
	methodEqGuard  = regexp.MustCompile(`r\.Method\s*==\s*http\.Method([A-Za-z]+)`)
	methodHelper   = regexp.MustCompile(`requireMethod\(\s*w\s*,\s*r\s*,\s*http\.Method([A-Za-z]+)\s*\)`)
)

// handlerBodies memetakan nama method handler -> body sumbernya.
func handlerBodies(t *testing.T, dir string) map[string]string {
	t.Helper()

	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatalf("cannot list handler sources: %v", err)
	}
	bodies := map[string]string{}
	for _, file := range files {
		if filepath.Ext(file) == ".go" && len(file) > 8 && file[len(file)-8:] == "_test.go" {
			continue
		}
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("cannot read %s: %v", file, err)
		}
		text := string(source)
		locs := funcDefAllRe.FindAllStringSubmatchIndex(text, -1)
		for i, loc := range locs {
			name := text[loc[2]:loc[3]]
			end := len(text)
			if i+1 < len(locs) {
				end = locs[i+1][0]
			}
			bodies[name] = text[loc[0]:end]
		}
	}
	return bodies
}

func TestHandlerGuardClaimsMatchHandlerSource(t *testing.T) {
	root := filepath.Join("..", "..")
	// Sejajar dengan openapi_contract_test.go: dari internal/contract naik empat
	// tingkat untuk mencapai akar repo.
	specPath := filepath.Join("..", "..", "..", "..", "docs", "api", "payment-service.openapi.json")

	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("cannot read %s: %v", specPath, err)
	}

	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("cannot parse %s: %v", specPath, err)
	}

	bodies := handlerBodies(t, filepath.Join(root, "internal", "handler"))
	if len(bodies) == 0 {
		t.Fatal("no handler bodies were extracted; the gate would pass vacuously")
	}

	type operation struct {
		path    string
		method  string
		handler string
		source  string
	}
	var guarded []operation
	unverified := 0

	for path, ops := range spec.Paths {
		for method, rawOp := range ops {
			switch method {
			case "get", "post", "put", "patch", "delete":
			default:
				continue
			}
			var op struct {
				Description string `json:"description"`
				Source      string `json:"x-method-source"`
			}
			if err := json.Unmarshal(rawOp, &op); err != nil {
				t.Fatalf("cannot parse operation %s %s: %v", method, path, err)
			}
			if op.Source != "handler-guard" {
				unverified++
				continue
			}
			name := ""
			if m := handlerNameRe.FindStringSubmatch(op.Description); m != nil {
				name = m[1]
			}
			guarded = append(guarded, operation{
				path: path, method: method, handler: name, source: op.Source,
			})
		}
	}

	if len(guarded) == 0 {
		t.Fatal("no handler-guard operation found; the gate would pass vacuously")
	}

	sort.Slice(guarded, func(i, j int) bool {
		if guarded[i].path == guarded[j].path {
			return guarded[i].method < guarded[j].method
		}
		return guarded[i].path < guarded[j].path
	})

	for _, op := range guarded {
		t.Run(op.method+" "+op.path, func(t *testing.T) {
			if op.handler == "" {
				t.Fatalf("spec claims handler-guard but names no handler in its description")
			}
			body, ok := bodies[op.handler]
			if !ok {
				t.Fatalf("handler %q named by the spec was not found in internal/handler", op.handler)
			}

			var allowed []string
			for _, m := range methodNotGuard.FindAllStringSubmatch(body, -1) {
				allowed = append(allowed, "!=:"+m[1])
			}
			for _, m := range methodEqGuard.FindAllStringSubmatch(body, -1) {
				allowed = append(allowed, "==:"+m[1])
			}
			for _, m := range methodHelper.FindAllStringSubmatch(body, -1) {
				allowed = append(allowed, "helper:"+m[1])
			}

			if len(allowed) == 0 {
				t.Fatalf("spec claims handler-guard for %s, but %s has no method guard at all",
					op.method, op.handler)
			}

			// Kontrak menulis metode huruf kecil (`post`), hasil regex memakai
			// bentuk Go (`Post`); perbandingan harus mengabaikan besar-kecil.
			want := strings.ToLower(op.method)
			matches := false
			for _, a := range allowed {
				if idx := strings.LastIndex(a, ":"); idx >= 0 &&
					strings.ToLower(a[idx+1:]) == want {
					matches = true
					break
				}
			}
			if !matches {
				t.Fatalf("spec records method %q for %s but %s guards %v",
					op.method, op.path, op.handler, allowed)
			}
		})
	}

	// Angka ini dicetak supaya sisa unverified selalu kelihatan; nilainya bukan
	// target, hanya keadaan yang dilaporkan apa adanya.
	t.Logf("handler-guard operations verified against source: %d; unverified (not claimed): %d",
		len(guarded), unverified)
}
