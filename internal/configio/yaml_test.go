package configio

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ygmrs/skillwire/internal/domain"
)

func TestProjectConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skillwire.yaml")
	cfg := domain.ProjectConfig{APIVersion: domain.APIVersionV1, Project: domain.ProjectOptions{DefaultEnvironment: domain.EnvironmentCI}, Components: &domain.ComponentRules{Include: []string{"services/**"}, Exclude: []string{"legacy/**"}}, Check: &domain.CheckOptions{FailOn: []string{"stale", "invalid-profile"}}}
	if err := WriteProjectConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := ReadProjectConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, cfg) {
		t.Fatalf("roundtrip got=%#v want=%#v", got, cfg)
	}
}

func TestOverridesRoundTripPreservesArgumentVector(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overrides.yaml")
	file := domain.OverrideFile{APIVersion: domain.APIVersionV1, Overrides: []domain.Override{{Capability: domain.CapabilityTestAll, Component: "orders-api", Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: "services/orders-api", Command: domain.Command{Executable: "uv", Arguments: []string{"run", "pytest", "-k", "a b"}}}}}}
	if err := WriteOverrides(path, file); err != nil {
		t.Fatal(err)
	}
	got, err := ReadOverrides(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, file) {
		t.Fatalf("roundtrip got=%#v want=%#v", got, file)
	}
}

func TestProjectConfigRejectsUnknownAndMisspelledFields(t *testing.T) {
	cases := map[string]string{
		"misspelled project key": "apiVersion: skillwire.dev/v1\nproject:\n  defaultEnvironmnt: local\n",
		"unknown top level":      "apiVersion: skillwire.dev/v1\nproject:\n  defaultEnvironment: local\nunknownSection:\n  value: true\n",
		"unknown nested key":     "apiVersion: skillwire.dev/v1\nproject:\n  defaultEnvironment: local\ncheck:\n  failWhen:\n    - stale\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "skillwire.yaml")
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadProjectConfig(path); err == nil {
				t.Fatalf("expected strict config error for:\n%s", content)
			}
		})
	}
}
