package utils

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadUUID(t *testing.T) {
	dir := t.TempDir()

	// Generates and persists a new UUID when .uuid does not exist.
	first, err := LoadUUID(dir)
	if err != nil {
		t.Fatalf("LoadUUID() returned error: %v", err)
	}
	if first == "" {
		t.Fatal("LoadUUID() returned empty UUID")
	}

	// Reloads the existing UUID on subsequent calls.
	second, err := LoadUUID(dir)
	if err != nil {
		t.Fatalf("LoadUUID() reload returned error: %v", err)
	}
	if second != first {
		t.Fatalf("reloaded UUID = %q, want %q", second, first)
	}

	// Regenerates UUID if the .uuid file is empty/whitespace.
	uuidPath := filepath.Join(dir, ".uuid")
	if err := os.WriteFile(uuidPath, []byte("   \n\t "), 0600); err != nil {
		t.Fatalf("write empty .uuid: %v", err)
	}

	regenerated, err := LoadUUID(dir)
	if err != nil {
		t.Fatalf("LoadUUID() after empty file returned error: %v", err)
	}
	if regenerated == "" {
		t.Fatal("regenerated UUID is empty")
	}
}
