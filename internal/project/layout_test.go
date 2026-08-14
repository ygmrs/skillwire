package project

import (
	"path/filepath"
	"testing"
)

func TestNewLayout(t *testing.T) {
	root := filepath.Join("tmp", "repo")
	layout := NewLayout(root)
	if layout.Directory != filepath.Join(root, ".skillwire") {
		t.Fatalf("unexpected directory %q", layout.Directory)
	}
	if layout.CapabilitiesLock != filepath.Join(root, ".skillwire", "capabilities.lock.json") {
		t.Fatalf("unexpected lock path %q", layout.CapabilitiesLock)
	}
}
