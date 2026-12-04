package evidock

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestInitCreatesOnlyEvidenceTemplate(t *testing.T) {
	root := filepath.Join(t.TempDir(), "new", "workspace")
	if err := NewWorkspaceService().Init(root); err != nil {
		t.Fatalf("init failed: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "evidence.yaml" || entries[0].IsDir() {
		t.Fatalf("init must create only evidence.yaml, got %v", entries)
	}
	got, err := os.ReadFile(filepath.Join(root, "evidence.yaml"))
	if err != nil || string(got) != defaultEvidenceYAML {
		t.Fatalf("evidence.yaml must match the template: %v", err)
	}
}

func TestInitFailsWithoutOverwritingExistingEvidence(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "evidence.yaml")
	custom := "evidence: [] # user-owned\n"
	if err := os.WriteFile(path, []byte(custom), 0644); err != nil {
		t.Fatal(err)
	}
	err := NewWorkspaceService().Init(root)
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("init must fail when evidence.yaml exists, got %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != custom {
		t.Fatalf("existing evidence must remain untouched: %v", err)
	}
}

func TestEvidenceTemplateIsEmptyAndExampleIsValid(t *testing.T) {
	var declaration struct {
		Evidence []struct {
			ID          string `yaml:"id"`
			Product     string `yaml:"product"`
			Requirement string `yaml:"requirement"`
			Path        string `yaml:"path"`
		} `yaml:"evidence"`
	}
	if err := yaml.Unmarshal([]byte(defaultEvidenceYAML), &declaration); err != nil {
		t.Fatal(err)
	}
	if len(declaration.Evidence) != 0 {
		t.Fatal("init must not invent evidence")
	}
	var example strings.Builder
	example.WriteString("evidence:\n")
	for _, line := range strings.Split(defaultEvidenceYAML, "\n") {
		if strings.HasPrefix(line, "# - ") || strings.HasPrefix(line, "#   ") {
			example.WriteString("  " + strings.TrimPrefix(line, "# ") + "\n")
		}
	}
	if err := yaml.Unmarshal([]byte(example.String()), &declaration); err != nil {
		t.Fatal(err)
	}
	if len(declaration.Evidence) != 1 {
		t.Fatalf("expected one example entry: %s", example.String())
	}
	entry := declaration.Evidence[0]
	if entry.ID != "ev-001" || entry.Product != "product-a" || entry.Requirement != "update-integrity" || entry.Path != "sources/update.go" {
		t.Fatalf("unexpected evidence example: %+v", entry)
	}
}
