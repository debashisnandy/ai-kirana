package fakegemini

import (
	"os"
	"path/filepath"
	"testing"
)

// writeTemp writes b to a temp file and returns its path (audio providers read files).
func writeTemp(t *testing.T, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "chunk.webm")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}
