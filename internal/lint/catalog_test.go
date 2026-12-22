package lint

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestCatalogCoversRegistry requires the runtime rule registry and the
// catalog to be mutually complete. A condition cannot ship without a catalog
// section, and a section cannot outlive its condition.
func TestCatalogCoversRegistry(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "reference", "catalog.md"))
	if err != nil {
		t.Fatal(err)
	}
	catalog := string(data)
	heading := regexp.MustCompile(`(?m)^## ([a-z0-9-]+) — (.+)$`)

	documented := map[string]string{}
	for _, m := range heading.FindAllStringSubmatch(catalog, -1) {
		if _, dup := documented[m[1]]; dup {
			t.Errorf("catalog documents condition %s twice", m[1])
		}
		documented[m[1]] = strings.TrimSpace(m[2])
	}

	ids := conditions()
	for _, condition := range ids {
		title, ok := documented[condition]
		if !ok {
			t.Errorf("condition %s has no catalog section", condition)
			continue
		}
		if want := ruleFor(condition).Title; title != want {
			t.Errorf("condition %s: catalog title %q, registry title %q", condition, title, want)
		}
	}
	registered := map[string]bool{}
	for _, condition := range ids {
		registered[condition] = true
	}
	for condition := range documented {
		if !registered[condition] {
			t.Errorf("catalog section %s has no registered condition", condition)
		}
	}
}
