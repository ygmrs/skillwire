package override

import (
	"fmt"
	"sort"

	"github.com/ygmrs/skillwire/internal/domain"
)

func Set(in []domain.Override, value domain.Override) ([]domain.Override, error) {
	if err := value.Validate(); err != nil {
		return nil, err
	}
	out := append([]domain.Override(nil), in...)
	for i, o := range out {
		if sameKey(o, value) {
			out[i] = value
			return sorted(out), nil
		}
	}
	out = append(out, value)
	return sorted(out), nil
}
func Remove(in []domain.Override, id domain.CapabilityID, component string, env domain.EnvironmentID) ([]domain.Override, error) {
	var out []domain.Override
	found := false
	for _, o := range in {
		if o.Capability == id && o.Component == component && o.Environment == env {
			found = true
			continue
		}
		out = append(out, o)
	}
	if !found {
		return nil, fmt.Errorf("override not found for %s/%s/%s", id, component, env)
	}
	return sorted(out), nil
}
func Find(in []domain.Override, id domain.CapabilityID, component string, env domain.EnvironmentID) (domain.Override, bool) {
	for _, o := range in {
		if o.Capability == id && o.Component == component && o.Environment == env {
			return o, true
		}
	}
	return domain.Override{}, false
}
func sameKey(a, b domain.Override) bool {
	return a.Capability == b.Capability && a.Component == b.Component && a.Environment == b.Environment
}
func sorted(in []domain.Override) []domain.Override {
	sort.Slice(in, func(i, j int) bool {
		if in[i].Capability != in[j].Capability {
			return in[i].Capability < in[j].Capability
		}
		if in[i].Component != in[j].Component {
			return in[i].Component < in[j].Component
		}
		return in[i].Environment < in[j].Environment
	})
	return in
}
