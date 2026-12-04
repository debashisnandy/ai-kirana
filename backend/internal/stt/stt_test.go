package stt

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestMockDeterministic(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.wav")
	os.WriteFile(p, []byte("x"), 0o644)
	a, _ := Mock{}.Transcribe(context.Background(), p, "audio/wav", "bn-IN")
	b, _ := Mock{}.Transcribe(context.Background(), p, "audio/wav", "bn-IN")
	if a.Text != b.Text || a.Language != "bn-IN" {
		t.Fatal("not deterministic/bn")
	}
}
