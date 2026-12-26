package contract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"
)

// Contract gate for payment-service.
//
// Why this file exists: payment-service is the money surface, and it was the one
// service with no committed OpenAPI document and no gate at all. admin-service
// already solved this for itself (apiContract.test.ts + docs/api/admin-service.openapi.json):
// a spec that is generated from the live router and compared two-way, so adding
// or removing a route without regenerating fails the build.
//
// payment-service registers its routes as literals inside cmd/api/main.go rather
// than through a router object, so the "live router" here is that registration
// table itself. Reading it means the gate cannot drift from what the process
// mounts.
//
// Scope, stated honestly: this gate compares PATHS in both directions. Methods are
// decided inside each handler (`r.Method != http.MethodPost`), and are not derived
// statically — the committed spec therefore records method assignments that were
// reviewed by hand, and the gate guarantees the path set, not the method set.
// Widening this to methods needs handler-level introspection, which is a separate
// piece of work and is NOT claimed here.

var routeLiteral = regexp.MustCompile(`mux\.Handle(?:Func)?\(\s*"([^"]+)"`)

// registeredPaths returns the path literals registered in the given source files.
func registeredPaths(t *testing.T, files ...string) []string {
	t.Helper()

	seen := map[string]struct{}{}
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("cannot read route source %s: %v", file, err)
		}
		for _, match := range routeLiteral.FindAllStringSubmatch(string(source), -1) {
			seen[match[1]] = struct{}{}
		}
	}

	paths := make([]string, 0, len(seen))
	for path := range seen {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func specPaths(t *testing.T, specPath string) []string {
	t.Helper()

	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf(
			"cannot read %s: %v\nGenerate it first: python scripts/api/generate_payment_openapi.py",
			specPath, err,
		)
	}

	var spec struct {
		OpenAPI string                     `json:"openapi"`
		Paths   map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("cannot parse %s: %v", specPath, err)
	}
	if spec.OpenAPI == "" {
		t.Fatalf("%s has no openapi version field", specPath)
	}

	paths := make([]string, 0, len(spec.Paths))
	for path := range spec.Paths {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func TestCommittedSpecMatchesRegisteredRoutes(t *testing.T) {
	root := filepath.Join("..", "..")
	registered := registeredPaths(t, filepath.Join(root, "cmd", "api", "main.go"))
	if len(registered) == 0 {
		t.Fatal("no routes were extracted from cmd/api/main.go; the gate would pass vacuously")
	}

	specPath := filepath.Join("..", "..", "..", "..", "docs", "api", "payment-service.openapi.json")
	documented := specPaths(t, specPath)

	documentedSet := make(map[string]struct{}, len(documented))
	for _, path := range documented {
		documentedSet[path] = struct{}{}
	}
	registeredSet := make(map[string]struct{}, len(registered))
	for _, path := range registered {
		registeredSet[path] = struct{}{}
	}

	var undocumented, stale []string
	for _, path := range registered {
		if _, ok := documentedSet[path]; !ok {
			undocumented = append(undocumented, path)
		}
	}
	for _, path := range documented {
		if _, ok := registeredSet[path]; !ok {
			stale = append(stale, path)
		}
	}

	if len(undocumented) > 0 {
		t.Errorf(
			"%d route(s) registered in main.go but missing from the spec: %v\n"+
				"Regenerate: python scripts/api/generate_payment_openapi.py",
			len(undocumented), undocumented,
		)
	}
	if len(stale) > 0 {
		t.Errorf(
			"%d path(s) in the spec are no longer registered: %v\n"+
				"Regenerate: python scripts/api/generate_payment_openapi.py",
			len(stale), stale,
		)
	}
}
