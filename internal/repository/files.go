package repository

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ygmrs/skillwire/internal/domain"
)

var ignoredDirectories = map[string]struct{}{
	".git": {}, ".hg": {}, ".svn": {}, ".idea": {}, ".vscode": {},
	"node_modules": {}, ".venv": {}, "venv": {}, "vendor": {},
	"dist": {}, "build": {}, "coverage": {}, ".next": {}, ".turbo": {},
	"bin": {}, ".skillwire": {}, "__pycache__": {},
}

var exactEvidenceNames = map[string]struct{}{
	"package.json": {}, "package-lock.json": {}, "pnpm-lock.yaml": {}, "pnpm-workspace.yaml": {},
	"pyproject.toml": {}, "uv.lock": {}, "poetry.lock": {}, "pytest.ini": {}, "tox.ini": {},
	"mypy.ini": {}, "pyrightconfig.json": {}, "ruff.toml": {}, ".ruff.toml": {}, "tsconfig.json": {}, "eslint.config.js": {},
	"eslint.config.mjs": {}, "eslint.config.cjs": {}, ".eslintrc": {}, ".eslintrc.json": {},
	"vitest.config.ts": {}, "vitest.config.js": {}, "jest.config.js": {}, "jest.config.ts": {},
	"Makefile": {}, "Taskfile.yml": {}, "Taskfile.yaml": {}, "justfile": {},
	"AGENTS.md": {}, "CLAUDE.md": {},
}

const (
	skillWireManagedStart = "<!-- skillwire:capabilities:start -->"
	skillWireManagedEnd   = "<!-- skillwire:capabilities:end -->"
)

// ReadEvidenceContent returns the repository-authored portion of an evidence
// file. SkillWire-owned managed blocks in AGENTS.md/CLAUDE.md are generated
// output, not repository intent, so they are excluded from both fingerprinting
// and documentation-command discovery.
func ReadEvidenceContent(root, rel string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	base := filepath.Base(rel)
	if base != "AGENTS.md" && base != "CLAUDE.md" {
		return data, nil
	}
	// Trailing blank lines are semantically irrelevant to documented `$ ...`
	// commands and may be introduced solely as a separator before a managed
	// block. Canonicalizing them prevents generated installation formatting from
	// perturbing the repository evidence fingerprint.
	return bytes.TrimRight(stripSkillWireManagedBlocks(data), " \t\r\n"), nil
}

func stripSkillWireManagedBlocks(data []byte) []byte {
	out := append([]byte(nil), data...)
	startMarker := []byte(skillWireManagedStart)
	endMarker := []byte(skillWireManagedEnd)
	for {
		start := bytes.Index(out, startMarker)
		if start < 0 {
			return out
		}
		relEnd := bytes.Index(out[start+len(startMarker):], endMarker)
		if relEnd < 0 {
			// Malformed managed markers remain visible as repository evidence so
			// check/export can surface the inconsistency rather than hiding it.
			return out
		}
		end := start + len(startMarker) + relEnd + len(endMarker)
		if end < len(out) && out[end] == '\r' {
			end++
		}
		if end < len(out) && out[end] == '\n' {
			end++
		}
		out = append(append([]byte(nil), out[:start]...), out[end:]...)
	}
}

func FindRoot(start string) (string, error) {
	abs, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		abs = filepath.Dir(abs)
	}
	for current := abs; ; current = filepath.Dir(current) {
		if exists(filepath.Join(current, ".git")) || exists(filepath.Join(current, ".skillwire")) {
			return current, nil
		}
		if current == filepath.Dir(current) {
			break
		}
	}
	return abs, nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func EvidenceFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root {
				if _, ok := ignoredDirectories[d.Name()]; ok {
					return filepath.SkipDir
				}
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if isEvidencePath(rel, d.Name()) {
			if d.Name() == "AGENTS.md" || d.Name() == "CLAUDE.md" {
				content, readErr := ReadEvidenceContent(root, rel)
				if readErr != nil {
					return readErr
				}
				if len(bytes.TrimSpace(content)) == 0 {
					return nil
				}
			}
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func isEvidencePath(rel, name string) bool {
	if _, ok := exactEvidenceNames[name]; ok {
		return true
	}
	if strings.HasPrefix(rel, ".github/workflows/") && (strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml")) {
		return true
	}
	return false
}

func FingerprintFile(root, rel string) (domain.Fingerprint, error) {
	data, err := ReadEvidenceContent(root, rel)
	if err != nil {
		return domain.Fingerprint{}, err
	}
	h := sha256.Sum256(data)
	return domain.Fingerprint{Algorithm: "sha256", Value: hex.EncodeToString(h[:])}, nil
}

func FingerprintEvidence(root string, files []string) (domain.Fingerprint, error) {
	h := sha256.New()
	for _, rel := range files {
		fp, err := FingerprintFile(root, rel)
		if err != nil {
			return domain.Fingerprint{}, err
		}
		_, _ = fmt.Fprintf(h, "%s\x00%s\n", rel, fp.Value)
	}
	return domain.Fingerprint{Algorithm: "sha256", Value: hex.EncodeToString(h.Sum(nil))}, nil
}

func Evidence(root, rel, description string) (domain.Evidence, error) {
	fp, err := FingerprintFile(root, rel)
	if err != nil {
		return domain.Evidence{}, err
	}
	return domain.Evidence{Path: rel, Fingerprint: fp, Description: description}, nil
}
