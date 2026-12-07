// Package docguard holds repository checks that keep agent-facing text in sync
// with the code it describes. It is a test-only package: each check reads the
// tree and fails when a documented structural claim stops being true.
package docguard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"assx/internal/lint"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestAgentIndexListsEveryRule keeps AGENTS.md and docs/rules one-to-one.
// A new rule file must be reachable from the root instructions, and a listed
// rule must exist.
func TestAgentIndexListsEveryRule(t *testing.T) {
	root := repoRoot(t)
	agents := readFile(t, root, "AGENTS.md")

	listed := map[string]bool{}
	for _, m := range regexp.MustCompile(`\]\((docs/rules/[^)#\s]+\.md)\)`).FindAllStringSubmatch(agents, -1) {
		listed[m[1]] = true
	}

	present := map[string]bool{}
	entries, err := os.ReadDir(filepath.Join(root, "docs", "rules"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") {
			present["docs/rules/"+entry.Name()] = true
		}
	}

	for path := range present {
		if !listed[path] {
			t.Errorf("%s exists but AGENTS.md does not list it", path)
		}
	}
	for path := range listed {
		if !present[path] {
			t.Errorf("AGENTS.md links %s but the file is missing", path)
		}
	}
}

// TestMarkdownLinksResolve fails on a relative link that points at a missing
// file or directory. It ignores external links, fragments, and fenced code.
func TestMarkdownLinksResolve(t *testing.T) {
	root := repoRoot(t)
	skipDir := map[string]bool{
		".git": true, ".pi": true, "ref": true, "node_modules": true,
		"dist": true, "target": true, ".codegraph": true,
	}
	link := regexp.MustCompile(`\[[^\]]*\]\(([^)\s]+)\)`)

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDir[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		for _, m := range link.FindAllStringSubmatch(stripCode(string(data)), -1) {
			target := m[1]
			if target == "" || strings.HasPrefix(target, "#") ||
				strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") ||
				strings.HasPrefix(target, "/") {
				continue
			}
			target = strings.SplitN(target, "#", 2)[0]
			target = strings.SplitN(target, "?", 2)[0]
			if target == "" {
				continue
			}
			if decoded, unescapeErr := url.PathUnescape(target); unescapeErr == nil {
				target = decoded
			}
			resolved := filepath.Join(filepath.Dir(path), filepath.FromSlash(target))
			if _, statErr := os.Stat(resolved); statErr != nil {
				t.Errorf("%s: link %q does not resolve", filepath.ToSlash(rel), m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// stripCode removes fenced blocks and inline code spans so link-like text
// inside examples does not count as a link.
func stripCode(markdown string) string {
	var out strings.Builder
	inFence := false
	for _, line := range strings.Split(markdown, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			out.WriteString("\n")
			continue
		}
		if inFence {
			out.WriteString("\n")
			continue
		}
		for {
			start := strings.IndexByte(line, '`')
			if start < 0 {
				break
			}
			end := strings.IndexByte(line[start+1:], '`')
			if end < 0 {
				break
			}
			line = line[:start] + line[start+1+end+1:]
		}
		out.WriteString(line)
		out.WriteString("\n")
	}
	return out.String()
}

// TestPackageLayers is the package graph. Every internal import edge must be
// listed here, and every Go package must have an entry. The table is the
// architecture rule; the surrounding prose only explains why.
func TestPackageLayers(t *testing.T) {
	root := repoRoot(t)
	allowed := map[string][]string{
		"cmd/assx": {
			"internal/analysis", "internal/ass", "internal/ass/renderer",
			"internal/fontcheck", "internal/fontreport", "internal/lint",
			"internal/lintreport", "internal/lsp", "internal/report/plain",
			"internal/report/pretty",
		},
		"internal/analysis":                        {"internal/ass", "internal/ass/renderer", "internal/lint"},
		"internal/ass":                             {},
		"internal/ass/renderer":                    {"internal/ass", "internal/ass/spec"},
		"internal/ass/renderer/cmd/genmatrix":      {},
		"internal/ass/renderer/cmd/genstylematrix": {},
		"internal/ass/spec":                        {},
		"internal/edit":                            {},
		"internal/fontcheck":                       {"internal/ass", "internal/ass/renderer", "internal/semantic"},
		"internal/fontreport":                      {"internal/ass/renderer", "internal/fontcheck", "internal/report", "internal/report/pretty"},
		"internal/lint":                            {"internal/ass", "internal/ass/renderer", "internal/ass/spec", "internal/edit", "internal/semantic"},
		"internal/lintreport":                      {"internal/ass", "internal/ass/renderer", "internal/lint", "internal/report"},
		"internal/lsp":                             {"internal/analysis", "internal/ass", "internal/ass/renderer", "internal/ass/spec", "internal/lint", "internal/semantic", "internal/sourcepos"},
		"internal/perftest":                        {},
		"internal/report":                          {},
		"internal/report/plain":                    {"internal/report"},
		"internal/report/pretty":                   {"internal/report"},
		"internal/semantic":                        {"internal/ass", "internal/ass/renderer", "internal/ass/spec"},
		"internal/sourcepos":                       {"internal/edit"},
	}

	actual := map[string]map[string]bool{}
	fset := token.NewFileSet()
	for _, base := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, base), func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			file, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if parseErr != nil {
				return parseErr
			}
			rel, relErr := filepath.Rel(root, filepath.Dir(path))
			if relErr != nil {
				return relErr
			}
			pkg := filepath.ToSlash(rel)
			if actual[pkg] == nil {
				actual[pkg] = map[string]bool{}
			}
			for _, imp := range file.Imports {
				quoted, unquoteErr := strconv.Unquote(imp.Path.Value)
				if unquoteErr != nil {
					return unquoteErr
				}
				if strings.HasPrefix(quoted, "assx/") {
					actual[pkg][strings.TrimPrefix(quoted, "assx/")] = true
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	for pkg, imports := range actual {
		want, ok := allowed[pkg]
		if !ok {
			t.Errorf("package %s has no entry in the layer table", pkg)
			continue
		}
		allowedSet := map[string]bool{}
		for _, imp := range want {
			allowedSet[imp] = true
		}
		for imp := range imports {
			if !allowedSet[imp] {
				t.Errorf("%s imports %s, which the layer table does not allow", pkg, imp)
			}
		}
		for _, imp := range want {
			if !imports[imp] {
				t.Errorf("%s no longer imports %s; remove the stale layer entry", pkg, imp)
			}
		}
	}
	for pkg := range allowed {
		if _, ok := actual[pkg]; !ok {
			t.Errorf("layer table lists %s but no package exists there", pkg)
		}
	}
}

// TestVersionPinsInSync keeps the golangci-lint pin identical in the hook
// configuration, CI, and the README sentence that names it.
func TestVersionPinsInSync(t *testing.T) {
	root := repoRoot(t)
	precommit := readFile(t, root, ".pre-commit-config.yaml")
	ci := readFile(t, root, ".github/workflows/ci.yml")
	readme := readFile(t, root, "README.md")

	revMatch := regexp.MustCompile(`(?m)^\s+rev:\s*(v\S+)\s*$`).FindStringSubmatch(precommit)
	if revMatch == nil {
		t.Fatal("no pinned rev in .pre-commit-config.yaml")
	}
	pin := revMatch[1]

	actionAt := strings.Index(ci, "golangci/golangci-lint-action")
	if actionAt < 0 {
		t.Fatal("CI has no golangci-lint action")
	}
	versionAt := strings.Index(ci[actionAt:], "version:")
	if versionAt < 0 {
		t.Fatal("golangci-lint action has no version pin")
	}
	line := strings.SplitN(ci[actionAt+versionAt:], "\n", 2)[0]
	ciPin := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "version:"))
	if strings.Trim(ciPin, `"'`) != pin {
		t.Errorf("golangci-lint pin differs: .pre-commit-config.yaml %s, CI %s", pin, ciPin)
	}
	if !strings.Contains(readme, pin) {
		t.Errorf("README.md does not name the pinned golangci-lint version %s", pin)
	}
}

// TestCatalogCoversRegistry keeps the user-facing condition catalog and the
// runtime rule registry mutually complete. A condition cannot ship without a
// catalog section, and a section cannot outlive its condition.
func TestCatalogCoversRegistry(t *testing.T) {
	root := repoRoot(t)
	catalog := readFile(t, root, "docs/reference/catalog.md")
	heading := regexp.MustCompile(`(?m)^## ([a-z0-9-]+) — (.+)$`)

	documented := map[string]string{}
	for _, m := range heading.FindAllStringSubmatch(catalog, -1) {
		if _, dup := documented[m[1]]; dup {
			t.Errorf("catalog documents condition %s twice", m[1])
		}
		documented[m[1]] = strings.TrimSpace(m[2])
	}

	conditions := lint.Conditions()
	for _, condition := range conditions {
		title, ok := documented[condition]
		if !ok {
			t.Errorf("condition %s has no catalog section", condition)
			continue
		}
		if want := lint.RuleFor(condition).Title; title != want {
			t.Errorf("condition %s: catalog title %q, registry title %q", condition, title, want)
		}
	}
	registered := map[string]bool{}
	for _, condition := range conditions {
		registered[condition] = true
	}
	for condition := range documented {
		if !registered[condition] {
			t.Errorf("catalog section %s has no registered condition", condition)
		}
	}
}

// TestStateMachineOwnersExist pins the owner paths named by the state-machine
// page. A renamed owner must update the page in the same change.
func TestStateMachineOwnersExist(t *testing.T) {
	root := repoRoot(t)
	doc := readFile(t, root, "docs/architecture/state-machines.md")
	pathPattern := regexp.MustCompile("`([^`]+\\.go)`")

	files := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == ".pi" || d.Name() == "ref" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".go") {
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			files[d.Name()] = append(files[d.Name()], filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, m := range pathPattern.FindAllStringSubmatch(doc, -1) {
		named := m[1]
		if strings.Contains(named, "/") {
			if _, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(named))); statErr != nil {
				t.Errorf("state-machine page names missing file %s", named)
			}
			continue
		}
		matches := files[filepath.Base(named)]
		switch len(matches) {
		case 0:
			t.Errorf("state-machine page names missing file %s", named)
		case 1:
		default:
			t.Errorf("state-machine page names ambiguous file %s: %v", named, matches)
		}
	}
}

// TestPerformanceBaselineContract pins the performance baseline to one
// reachable measurement. The baseline file records the measured commit, the
// sample count, and the command. Every benchmark the page's reproduce command
// selects must appear with all samples, so a renamed or dropped benchmark
// cannot leave the baseline silently incomplete.
func TestPerformanceBaselineContract(t *testing.T) {
	root := repoRoot(t)
	doc := readFile(t, root, "docs/development/performance.md")

	link := regexp.MustCompile(`(?m)^- Raw benchstat input: \[[^\]]+\]\(([^)]+)\)`).FindStringSubmatch(doc)
	if link == nil {
		t.Fatal("performance page has no raw benchstat input link")
	}
	name := link[1]
	baseline := strings.ReplaceAll(readFile(t, root, "docs/development/"+name), "\r\n", "\n")
	doc = strings.ReplaceAll(doc, "\r\n", "\n")

	header := regexp.MustCompile(`(?m)^# commit: ([0-9a-f]{40})$`).FindStringSubmatch(baseline)
	if header == nil {
		t.Fatalf("%s has no full measured commit header", name)
	}
	commit := header[1]
	if short := commit[:7]; !strings.Contains(name, short) {
		t.Errorf("baseline file name %q does not carry the measured commit %s", name, short)
	}
	if !strings.Contains(baseline, "\ngoarch: ") {
		t.Errorf("%s has no OS/architecture header", name)
	}
	samplesMatch := regexp.MustCompile(`(?m)^# samples: (\d+)$`).FindStringSubmatch(baseline)
	if samplesMatch == nil {
		t.Fatalf("%s has no sample-count header", name)
	}
	samples, err := strconv.Atoi(samplesMatch[1])
	if err != nil || samples < 5 {
		t.Fatalf("%s records %q samples, want at least 5", name, samplesMatch[1])
	}

	selection := regexp.MustCompile(`-bench 'Benchmark\(([^)]+)\)\$'`).FindStringSubmatch(doc)
	if selection == nil {
		t.Fatal("performance page has no -bench selection")
	}
	for _, benchmark := range strings.Split(selection[1], "|") {
		benchmark = strings.TrimSpace(benchmark)
		pattern := regexp.MustCompile(`(?m)^Benchmark` + regexp.QuoteMeta(benchmark) + `(?:/|\s)`)
		if got := len(pattern.FindAllString(baseline, -1)); got < samples {
			t.Errorf("baseline has %d %s samples, want at least %d", got, benchmark, samples)
		}
	}
}

// TestDialogueParserIsUnique pins the syntax page claim that
// ParseConcreteDialogue is the only dialogue parser exported by internal/ass.
func TestDialogueParserIsUnique(t *testing.T) {
	root := repoRoot(t)
	dialogueParser := regexp.MustCompile(`^Parse.*Dialogue$`)
	var found []string
	fset := token.NewFileSet()
	entries, err := os.ReadDir(filepath.Join(root, "internal", "ass"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(root, "internal", "ass", entry.Name())
		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name == nil || !ast.IsExported(fn.Name.Name) {
				continue
			}
			if dialogueParser.MatchString(fn.Name.Name) {
				found = append(found, fn.Name.Name)
			}
		}
	}
	sort.Strings(found)
	if len(found) != 1 || found[0] != "ParseConcreteDialogue" {
		t.Fatalf("internal/ass dialogue parsers = %v, want [ParseConcreteDialogue]", found)
	}
}

// TestCIFuzzTargetsCoverEveryFuzzFunction keeps the fuzz inventory and the CI
// matrix in sync. A new target must appear in both the PR smoke job and the
// nightly long job, and the workflow must run the full race suite.
func TestCIFuzzTargetsCoverEveryFuzzFunction(t *testing.T) {
	root := repoRoot(t)
	ci := readFile(t, root, ".github/workflows/ci.yml")
	pattern := regexp.MustCompile(`(?m)^func (Fuzz\w+)\(f \*testing\.F\)`)

	var targets []string
	for _, base := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, base), func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			for _, match := range pattern.FindAllStringSubmatch(string(data), -1) {
				targets = append(targets, match[1])
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	sort.Strings(targets)
	if len(targets) == 0 {
		t.Fatal("no fuzz targets found")
	}
	for _, target := range targets {
		if got := strings.Count(ci, "name: "+target); got < 3 {
			t.Errorf("fuzz target %s appears %d times in CI; want PR, nightly, and weekly entries", target, got)
		}
	}
	if !strings.Contains(ci, "go test -race ./...") {
		t.Error("CI does not run go test -race ./...")
	}
}

// TestHardeningLintersEnabled pins the linter set that guards the hardening
// gate. Each linter maps to a defect class; the config must keep at least ten
// enabled, including the six added for the gate.
func TestHardeningLintersEnabled(t *testing.T) {
	root := repoRoot(t)
	config := readFile(t, root, ".golangci.yml")
	required := []string{"copyloopvar", "errorlint", "exhaustive", "gocritic", "misspell", "nilerr"}
	if strings.TrimSpace(config) == "" {
		t.Fatal("linter config is empty")
	}
	for _, name := range required {
		if !strings.Contains(config, "- "+name) {
			t.Errorf("linter %s is not enabled", name)
		}
	}
	enabled := 0
	inEnable := false
	for _, line := range strings.Split(config, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "enable:":
			inEnable = true
		case inEnable && strings.HasPrefix(trimmed, "- "):
			enabled++
		case inEnable && trimmed != "":
			inEnable = false
		}
	}
	if enabled < 10 {
		t.Fatalf("enabled linters = %d, want at least 10", enabled)
	}
}
