package override

import (
	"testing"

	"github.com/ygmrs/skillwire/internal/domain"
)

func value(cap domain.CapabilityID, component string) domain.Override {
	return domain.Override{Capability: cap, Component: component, Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: ".", Command: domain.Command{Executable: "go", Arguments: []string{"test", "./..."}}}}
}

func TestSetReplacesSameTupleAndSorts(t *testing.T) {
	first := value(domain.CapabilityTestAll, "z")
	second := value(domain.CapabilityBuild, "a")
	got, err := Set([]domain.Override{first}, second)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Capability != domain.CapabilityBuild {
		t.Fatalf("unexpected order %#v", got)
	}
	replacement := first
	replacement.Resolution.Command.Arguments = []string{"test", "-run", "Focused"}
	got, err = Set(got, replacement)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("duplicate tuple created: %#v", got)
	}
	found, ok := Find(got, domain.CapabilityTestAll, "z", domain.EnvironmentLocal)
	if !ok || len(found.Resolution.Command.Arguments) != 3 {
		t.Fatalf("replacement missing %#v", found)
	}
}
