package schemas

import (
	"encoding/json"
	"testing"
)

func TestEmbeddedSchemasAreValidJSON(t *testing.T) {
	names := Names()
	if len(names) < 5 {
		t.Fatalf("expected at least 5 schemas, got %d", len(names))
	}
	for _, name := range names {
		data, ok := Get(name)
		if !ok {
			t.Fatalf("schema %q not found", name)
		}
		var value any
		if err := json.Unmarshal(data, &value); err != nil {
			t.Fatalf("schema %q is invalid JSON: %v", name, err)
		}
	}
}
