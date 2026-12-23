//go:build !windows

package codex

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocateStartsTheCodexOnPathDirectly(t *testing.T) {
	dir := t.TempDir()
	codex := filepath.Join(dir, "codex")
	if err := os.WriteFile(codex, []byte("#!/usr/bin/env node\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	program, err := locate()

	if err != nil || program.Path() != codex {
		t.Errorf("locate = %q, %v, want %s", program.Path(), err, codex)
	}
}
