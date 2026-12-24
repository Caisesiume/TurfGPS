package config

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Bind the register to both release documents without requiring a Markdown
// file on the deployment host. Reject ambiguous sections and malformed rows.
func enforcementSection(t *testing.T, file, heading string) []string {
	t.Helper()
	data, err := os.ReadFile("../../../docs/" + file)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	start := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == heading {
			if start >= 0 {
				t.Fatalf("%s repeats %q", file, heading)
			}
			start = i + 1
		}
	}
	if start < 0 {
		t.Fatalf("%s missing %q", file, heading)
	}
	lines = lines[start:]
	for i, line := range lines {
		if strings.HasPrefix(line, "#") {
			return lines[:i]
		}
	}
	return lines
}

func TestOwedRegistryAgreesWithTheSection(t *testing.T) {
	lines := enforcementSection(t, "CalculationSpecification.md", "### Enforcement constants that do not yet exist")
	const marker = `(?:[*+-]|\d{1,9}[.)])\s+`
	list := regexp.MustCompile("^" + marker)
	bullet := regexp.MustCompile("^" + marker + `\*\*(.+?)\*\*`)
	var names, want []string
	for _, line := range lines {
		if !list.MatchString(strings.TrimSpace(line)) {
			continue
		}
		match := bullet.FindStringSubmatch(line)
		if match == nil {
			t.Fatalf("unrecognized owed constant %q", line)
		}
		names = append(names, match[1])
	}
	for _, c := range owed {
		want = append(want, c.documentedName)
	}
	slices.Sort(names)
	slices.Sort(want)
	if len(names) == 0 || !slices.Equal(names, want) || len(slices.Compact(want)) != len(names) {
		t.Fatalf("FR-091 register %q must match the unique owed constants %q", want, names)
	}
}

func TestDeploymentTableAgreesWithTheRegistry(t *testing.T) {
	lines := enforcementSection(t, "DEPLOYMENT.md", "### Where the deployment configuration lives")
	var rows, want []string
	tables := 0
	for i, line := range lines {
		if !strings.HasPrefix(line, "| Variable |") {
			continue
		}
		tables++
		for _, row := range lines[i+1:] {
			if !strings.HasPrefix(row, "|") {
				break
			}
			if strings.Trim(row, "|-: ") != "" {
				rows = append(rows, strings.TrimSpace(row))
			}
		}
	}
	for _, c := range owed {
		want = append(want, "| `"+c.envVar+"` | "+c.documentedName+" |")
	}
	slices.Sort(rows)
	slices.Sort(want)
	if tables != 1 || !slices.Equal(rows, want) {
		t.Fatalf("deployment settings %q, want %q in one table", rows, want)
	}
}
