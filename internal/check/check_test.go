package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ygmrs/skillwire/internal/discovery"
	"github.com/ygmrs/skillwire/internal/state"
	"github.com/ygmrs/skillwire/internal/testutil"
)

func TestStaticCheckDetectsDriftWithoutExecution(t *testing.T) {
	root := testutil.CopyTree(t, filepath.Join("..", "..", "testdata", "repositories", "node-pnpm-workspace"))
	analyzer := discovery.NewAnalyzer()
	analysis, err := analyzer.Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	store := state.New(root)
	stored, err := store.Initialize(analysis)
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := store.LoadProfiles()
	if err != nil {
		t.Fatal(err)
	}

	current, err := CurrentLock(analysis, store)
	if err != nil {
		t.Fatal(err)
	}
	report := Static(root, analysis, current, stored, profiles)
	if !report.Empty() || report.Executed {
		t.Fatalf("clean report=%+v", report)
	}

	workflow := filepath.Join(root, ".github", "workflows", "orders-ci.yml")
	data, err := os.ReadFile(workflow)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.ReplaceAll(string(data), "test:unit", "test:ci"))
	if err := os.WriteFile(workflow, data, 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := analyzer.Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	current, err = CurrentLock(changed, store)
	if err != nil {
		t.Fatal(err)
	}
	report = Static(root, changed, current, stored, profiles)
	if report.Executed {
		t.Fatal("static check must never execute")
	}
	if !report.Has(KindStale) {
		t.Fatalf("expected stale report, got %+v", report)
	}
}
