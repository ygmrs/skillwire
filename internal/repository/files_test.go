package repository

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvidenceFingerprintIgnoresOrdinarySourceFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"name":"x","scripts":{"test":"vitest"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.ts"), []byte(`export const x = 1`), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := EvidenceFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != "package.json" {
		t.Fatalf("evidence=%v", files)
	}
	first, err := FingerprintEvidence(root, files)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.ts"), []byte(`export const x = 2`), 0o644); err != nil {
		t.Fatal(err)
	}
	files2, err := EvidenceFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	second, err := FingerprintEvidence(root, files2)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("source-only edit changed evidence fingerprint: %v -> %v", first, second)
	}
}

func TestEvidenceIncludesSupportedExternalConfigs(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"pytest.ini", "ruff.toml", ".ruff.toml", "pyrightconfig.json", "vitest.config.ts", "tsconfig.json", "AGENTS.md"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, err := EvidenceFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, f := range files {
		got[f] = true
	}
	for _, name := range []string{"pytest.ini", "ruff.toml", ".ruff.toml", "pyrightconfig.json", "vitest.config.ts", "tsconfig.json", "AGENTS.md"} {
		if !got[name] {
			t.Errorf("missing evidence file %s", name)
		}
	}
}

func TestManagedAgentExportDoesNotCreateSelfReferentialEvidence(t *testing.T) {
	root := t.TempDir()
	managed := "<!-- skillwire:capabilities:start -->\n# generated\n<!-- skillwire:capabilities:end -->\n"
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte(managed), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := EvidenceFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file == "AGENTS.md" {
			t.Fatalf("generated-only managed AGENTS.md became repository evidence: %v", files)
		}
	}
}

func TestManagedAgentBlockDoesNotChangeUserEvidenceFingerprint(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "AGENTS.md")
	user := []byte("# User guidance\n\n$ npm test\n")
	if err := os.WriteFile(path, user, 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := FingerprintFile(root, "AGENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	managed := append(append([]byte(nil), user...), []byte("\n<!-- skillwire:capabilities:start -->\n# generated\n<!-- skillwire:capabilities:end -->\n")...)
	if err := os.WriteFile(path, managed, 0o644); err != nil {
		t.Fatal(err)
	}
	after, err := FingerprintFile(root, "AGENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatalf("managed block changed user-authored evidence fingerprint: %v -> %v", before, after)
	}
	content, err := ReadEvidenceContent(root, "AGENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "# generated") || !strings.Contains(string(content), "$ npm test") {
		t.Fatalf("evidence content was not normalized correctly: %q", content)
	}
}
